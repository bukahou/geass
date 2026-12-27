package internal

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/conformance"
	"github.com/bukahou/akasha/pkg/idp/conformance/fakeupstream"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"gorm.io/gorm"

	contract "github.com/bukahou/geass/api/openapi"
	"github.com/bukahou/geass/internal/gateway"
	"github.com/bukahou/geass/internal/gateway/account"
	"github.com/bukahou/geass/internal/gateway/authlimit"
	gatewayclient "github.com/bukahou/geass/internal/gateway/client"
	gatewayconfig "github.com/bukahou/geass/internal/gateway/config"
	"github.com/bukahou/geass/internal/gateway/contractcheck"
	"github.com/bukahou/geass/internal/gateway/keywordguard"
	"github.com/bukahou/geass/internal/gateway/middleware"
	gatewayv2 "github.com/bukahou/geass/internal/gateway/v2"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user"
	userclient "github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/identitykernel"
	"github.com/bukahou/geass/internal/user/mailer"
	"github.com/bukahou/geass/pkg/server"
	_ "github.com/bukahou/geass/pkg/server/nethttp"
)

// 第三方登录的完整往返: 浏览器 → 网关 (真的装配) → user 服务 (真的装配, 连 TiDB) → 假的上游。
// 令牌由 stubSigner 签, 其余都是线上那一套代码; 两个服务都用 server.Run 起, 追踪与访问日志也走真的。

const (
	webOrigin  = "https://web.example.test"
	browserUA  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"
	browserIP  = "203.0.113.7"
	rootSecret = "roundtrip-root-secret-0123456789abcdef"
)

// socialEnv 一套起好的网关 + user 服务 + 假上游。
type socialEnv struct {
	t          *testing.T
	db         *gorm.DB
	upstream   *fakeupstream.Server
	gatewayURL string
	tag        string // 本用例独有; 上游编号与邮箱 (⇒ 用户名) 都以它开头
	logs       *lockedBuffer
	spans      *tracetest.SpanRecorder
	background *user.Background
	userURL    string
}

type socialOptions struct {
	mode      account.SocialLoginMode
	admission string
	// upstreamDown 上游从一开始就连不上
	upstreamDown bool
	// kernelOff user 服务没配上游
	kernelOff bool
	// bareConfig user 服务没配前端地址与根密钥
	bareConfig bool
	// silent user 服务不发信
	silent bool

	// 以下给本地账号的往返测试用 (local_account_harness_test.go); 不给时用替身, 或与没配相同
	signer     userclient.AuthClient      // 签令牌; 不给 = stubSigner
	verifier   gatewayclient.AuthClient   // 网关验令牌; 不给 = 没有要登录的请求
	epochs     localaccount.EpochStore    // 吊销纪元, 两个服务共用
	messages   localaccount.MessageSender // 发信; 不给 = 不发
	reuseGrace time.Duration              // 续期的重用宽限
	userDB     *gorm.DB                   // user 服务单独用的连接; 不给 = 与测试同一个
}

func newSocialEnv(t *testing.T, opts socialOptions) *socialEnv {
	t.Helper()
	if opts.mode == "" {
		opts.mode = account.SocialLoginKernel
	}
	if opts.admission == "" {
		opts.admission = "all"
	}
	e := &socialEnv{
		t: t, db: testdb.Open(t), upstream: fakeupstream.New(t),
		tag: fmt.Sprintf("rt%d", time.Now().UnixNano()), logs: &lockedBuffer{}, spans: tracetest.NewSpanRecorder(),
	}
	t.Cleanup(e.deleteRows)
	e.captureTelemetry()
	userURL, gatewayURL := freeAddr(t), freeAddr(t)
	e.gatewayURL, e.userURL = "http://"+gatewayURL, "http://"+userURL
	e.startUser(userURL, opts)
	e.startGateway(gatewayURL, "http://"+userURL, opts)
	return e
}

func (e *socialEnv) startUser(addr string, opts socialOptions) {
	admission, err := identitykernel.ParseAdmission(opts.admission)
	if err != nil {
		e.t.Fatal(err)
	}
	upstream := identitykernel.GoogleUpstream(e.upstream.ClientID, e.upstream.ClientSecret)
	upstream.IssuerURL = e.upstream.URL
	if opts.upstreamDown {
		upstream.IssuerURL = "http://" + freeAddr(e.t)
	}
	deps := user.Deps{
		DB: e.db, AuthClient: stubSigner{}, Messages: mailer.NewNoopMailer(), Epochs: opts.epochs, RefreshReuseGrace: opts.reuseGrace,
		VerificationPepper: []byte("roundtrip-pepper-0123456789"),
		MailHourlyLimit:    1_000_000, // 全站合计只有一个键, 几个包的测试在同一个库里一起计
		AccessTokenTTL:     15 * time.Minute,
		RefreshTokenTTL:    time.Hour, LoginsKeptFor: 24 * time.Hour,
		Admission: admission, FrontendBaseURL: webOrigin, AuthRootSecret: rootSecret,
		SocialLogin: &identitykernel.SocialConfig{
			PublicURL: e.gatewayURL, FrontendBaseURL: webOrigin, RootSecret: rootSecret, Upstream: upstream, Admission: admission,
		},
	}
	if opts.kernelOff {
		deps.SocialLogin = nil
	}
	if opts.bareConfig {
		deps.FrontendBaseURL, deps.AuthRootSecret = "", ""
	}
	if opts.signer != nil {
		deps.AuthClient = opts.signer
	}
	if opts.messages != nil && !opts.silent {
		deps.Messages = opts.messages
	}
	if opts.userDB != nil {
		deps.DB = opts.userDB
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.t.Cleanup(cancel)
	mux := http.NewServeMux()
	if e.background, err = user.Register(ctx, mux, deps); err != nil {
		e.t.Fatalf("装配 user 服务: %v", err)
	}
	e.background.Start(ctx)
	e.t.Cleanup(e.drain) // 在途的信与登录记录写完了再删行
	e.serve(addr, mux)
}

// startGateway 按 cmd/gateway 的次序装配 /api/ 与 /api/v2/ 两支; 免登录的地址用配置里的缺省值, 漏放行一条就在这里失败。
// v2 只接了 user 服务, 请求按契约校验并拦截。
func (e *socialEnv) startGateway(addr, userURL string, opts socialOptions) {
	for name, value := range map[string]string{
		"GEASS_AKASHA_COOKIE_SECURE": "false", "GEASS_GATEWAY_CORS_ORIGINS": webOrigin, "GEASS_GATEWAY_REVOCATION_STORE": "none",
		"GEASS_GATEWAY_SOCIAL_LOGIN": string(opts.mode), "GEASS_GATEWAY_CONTRACT_CHECK": "enforce",
	} {
		e.t.Setenv(name, value)
	}
	cfg, err := gatewayconfig.LoadConfig()
	if err != nil {
		e.t.Fatal(err)
	}
	users := gatewayclient.NewUserClients(userURL)
	var social gateway.RouteRegistrar
	if cfg.SocialLogin == account.SocialLoginKernel {
		if social, err = account.NewSocialLoginForwarder(userURL, webOrigin); err != nil {
			e.t.Fatal(err)
		}
	} else {
		social = account.NewOIDCHandler(context.Background(), account.OIDCConfig{
			Issuer: e.upstream.URL, ClientID: e.upstream.ClientID, ClientSecret: e.upstream.ClientSecret,
			RedirectURL: e.gatewayURL + "/api/auth/oidc/callback", CookieSecret: rootSecret, FrontendBaseURL: webOrigin,
		}, users, slog.Default())
	}
	bff := gateway.NewBFFHandler(users, social, slog.Default())
	perms := gatewayclient.NewPermissionClient(users)
	bffV2 := gatewayv2.NewHandler(&gatewayclient.MediaClients{}, nil, nil, nil, users.User, nil, perms, gateway.ErrorWriters(),
		keywordguard.NewGuard(cfg.SearchPerMinute, cfg.SearchBurst), slog.Default())
	check, err := contractcheck.New(contract.GatewayV2, cfg.ContractCheck, gateway.ErrorWriters().WriteError, slog.Default())
	if err != nil {
		e.t.Fatal(err)
	}
	auth := middleware.NewRESTAuth(opts.verifier, perms, cfg.RESTPublicPathList(), cfg.RESTPublicPrefixList(),
		cfg.RESTRolePrefixList(), cfg.RESTAdminPrefixList(), slog.Default(),
		middleware.WithRevocationChecker(localaccount.NewRevocationChecker(opts.epochs)))
	limit := authlimit.Middleware(cfg.AuthQuotas(), gateway.ErrorWriters().WriteError)
	mux := http.NewServeMux()
	cors := middleware.NewCORS(cfg.CORSOrigins())
	mux.Handle("/api/v2/", server.RecordRoute(bffV2)(cors(limit(auth.Handler(check.Handler(bffV2))))))
	mux.Handle("/api/", server.RecordRoute(bff)(cors(limit(auth.Handler(bff)))))
	limits := middleware.NewRequestLimits(middleware.BodyLimits{Ordinary: cfg.MaxRequestBody, Admin: cfg.MaxAdminRequestBody}, cfg.RequestTimeout)
	e.serve(addr, middleware.SecurityHeaders(limits(mux)), server.WithRouteNames())
}

// serve 用线上同一个入口起服务, 等它能连上; 用例结束时停掉并等它退出。
func (e *socialEnv) serve(addr string, h http.Handler, opts ...server.Option) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx, server.Config{Addr: addr}, h, opts...) }()
	e.t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			e.t.Errorf("服务 %s 退出: %v", addr, err)
		}
	})
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		conn, err := net.Dial("tcp", addr)
		if err == nil {
			_ = conn.Close()
			return
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("服务 %s 5 秒内没起来: %v", addr, err)
		}
	}
}

// drain 等在途的信与登录记录做完。
func (e *socialEnv) drain() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	e.background.Drain(ctx)
}

// captureTelemetry 收下两个服务的全部日志与 span。
func (e *socialEnv) captureTelemetry() {
	previousLogger, previousProvider, previousPropagator := slog.Default(), otel.GetTracerProvider(), otel.GetTextMapPropagator()
	slog.SetDefault(slog.New(slog.NewJSONHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(e.spans)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	e.t.Cleanup(func() {
		slog.SetDefault(previousLogger)
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
	})
}

// deleteRows 只删本用例建的: 用户名与上游编号都带着它的标记。
func (e *socialEnv) deleteRows() {
	for _, table := range []string{"user_sessions", "user_logins"} {
		e.db.Exec("DELETE FROM "+table+" WHERE user_id IN (SELECT id FROM users WHERE username LIKE ?)", e.tag+"%")
	}
	e.db.Exec("DELETE FROM identities WHERE subject LIKE ?", e.tag+"%")
	e.db.Exec("DELETE FROM users WHERE username LIKE ?", e.tag+"%")
}

// person 上游那边的一个人。
func (e *socialEnv) person(label string) conformance.TestUser {
	return conformance.TestUser{
		Key: e.tag + "-" + label, Email: e.tag + "-" + label + "@example.test", Name: "名字 " + label, Picture: "https://img.example.test/" + label,
	}
}

func (e *socialEnv) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.Raw(query, args...).Scan(&n).Error; err != nil {
		e.t.Fatal(err)
	}
	return n
}

// ============ 浏览器 ============

// browser 一个有自己 cookie 的浏览器; 一步一步走, 不自动跟随跳转。
type browser struct {
	e      *socialEnv
	client *http.Client
}

func (e *socialEnv) browser() *browser {
	jar, err := cookiejar.New(nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return &browser{e: e, client: &http.Client{Jar: jar, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// follow 打开一个地址, 返回它跳去哪里 (相对地址按当前页补全)。不是 302 就失败。
func (b *browser) follow(address string) *url.URL {
	b.e.t.Helper()
	location, err := b.tryFollow(address)
	if err != nil {
		b.e.t.Fatal(err)
	}
	return location
}

func (b *browser) tryFollow(address string) (*url.URL, error) {
	r, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", browserUA)
	r.Header.Set("CF-Connecting-IP", browserIP)
	// 浏览器自己写的内部头: 都不该起作用
	r.Header.Set("X-Geass-Client-Ip", "198.51.100.66")
	resp, err := b.client.Do(r)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusFound {
		return nil, fmt.Errorf("%s: 状态码 %d, 期望 302; %s", r.URL.Path, resp.StatusCode, body)
	}
	return resp.Location()
}

// toUpstream 从固定入口走到上游的授权页 (中间可能经过本站的出发端点), 返回授权页的地址。
func (b *browser) toUpstream(next string) (*url.URL, error) {
	location, err := b.tryFollow(b.e.gatewayURL + "/api/auth/oidc/start?next=" + url.QueryEscape(next))
	for err == nil && strings.HasPrefix(location.String(), b.e.gatewayURL) {
		location, err = b.tryFollow(location.String())
	}
	return location, err
}

// signIn 走完一次登录, 返回最后落在哪 (前端或 App 的地址)。
func (b *browser) signIn(who conformance.TestUser, next string) *url.URL {
	b.e.t.Helper()
	landing, err := b.trySignIn(who, next)
	if err != nil {
		b.e.t.Fatal(err)
	}
	return landing
}

func (b *browser) trySignIn(who conformance.TestUser, next string) (*url.URL, error) {
	authorize, err := b.toUpstream(next)
	if err != nil {
		return nil, err
	}
	callback, err := b.approve(authorize, who)
	if err != nil {
		return nil, err
	}
	return b.tryFollow(callback.String())
}

// approve 这个人在上游同意登录, 返回上游把浏览器送回的回调地址 (带授权码)。
func (b *browser) approve(authorize *url.URL, who conformance.TestUser) (*url.URL, error) {
	b.e.upstream.Approve(authorize.Query().Get("state"), who)
	return b.tryFollow(authorize.String())
}

// signedIn 从落点里取出令牌, 解出登录的是谁。
type signedIn struct {
	userID, sessionID       string
	access, refresh, expiry string
	next                    string
}

func parseSignedIn(landing *url.URL) (signedIn, error) {
	fragment, err := url.ParseQuery(landing.Fragment)
	if err != nil {
		return signedIn{}, err
	}
	out := signedIn{access: fragment.Get("access_token"), refresh: fragment.Get("refresh_token"), expiry: fragment.Get("expires_in"), next: fragment.Get("next")}
	raw, ok := strings.CutPrefix(out.access, stubTokenPrefix)
	if !ok || out.refresh == "" {
		return out, fmt.Errorf("没有登录成功, 落在 %s", landing.Redacted())
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return out, err
	}
	out.userID, out.sessionID, _ = strings.Cut(string(decoded), "|")
	return out, nil
}

func mustSignedIn(t *testing.T, landing *url.URL) signedIn {
	t.Helper()
	out, err := parseSignedIn(landing)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// ============ 替身 ============

const stubTokenPrefix = "stub-access-token."

// stubSigner 代替 auth 服务签令牌: 内容可以解回来, 用来核对登录进了哪个账号、哪条会话。
type stubSigner struct{}

func (stubSigner) Sign(_ context.Context, in userclient.SignInput) (*userclient.SignResult, error) {
	claims, ttl := in.Claims, in.TTL
	if claims.GetUserId() == "" || claims.GetSessionId() == "" {
		return nil, errors.New("令牌内容不全")
	}
	now := time.Now()
	return &userclient.SignResult{
		Token:    stubTokenPrefix + base64.RawURLEncoding.EncodeToString([]byte(claims.GetUserId()+"|"+claims.GetSessionId())),
		IssuedAt: now, ExpiresAt: now.Add(ttl),
	}, nil
}

// lockedBuffer 能被并发写的缓冲 (两个服务同时写日志)。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}
