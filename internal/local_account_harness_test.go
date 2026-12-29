package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/bukahou/akasha/pkg/idp/localaccount/memstore"
	"golang.org/x/crypto/bcrypt"

	gatewayapi "github.com/bukahou/geass/gen/openapi"
	"github.com/bukahou/geass/internal/auth"
	"github.com/bukahou/geass/internal/auth/jwt"
	gatewayclient "github.com/bukahou/geass/internal/gateway/client"
	userclient "github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/identity"
)

// 本地账号的完整往返: 设备 → 网关 → user 服务 (身份内核, 连 TiDB) → auth 服务签、验令牌 → 发信服务器。
// 三个服务都是真的装配; 只有吊销纪元放在内存里 (线上是 Redis, 它自己的测试在 pkg/revocationstore)。

const goodPassword = "correct horse battery"

// localEnv 一套起好的网关 + user + auth 服务 + 收信服务器。
type localEnv struct {
	*socialEnv
	inbox  *smtpInbox
	verify gatewayclient.AuthClient
	users  *gatewayclient.UserClients // 直接调 user 服务的后台接口
	subnet string                     // 本用例独有的来源网段 (/48), 免得别的用例的失败次数算到这里
}

func newLocalEnv(t *testing.T, opts socialOptions) *localEnv {
	t.Helper()
	// 默认的额度按一分钟算, 一个用例里会连着登录很多次; 限频率另有测试
	for _, group := range []string{"LOGIN", "REGISTRATION", "RECOVERY"} {
		t.Setenv("GEASS_GATEWAY_LIMIT_"+group, "6000/6000")
	}
	codec, err := jwt.NewCodec("roundtrip-jwt-secret-0123456789abcdef", "geass-auth")
	if err != nil {
		t.Fatal(err)
	}
	inbox := newSMTPInbox(t)
	authMux, authAddr := http.NewServeMux(), freeAddr(t)
	auth.Register(authMux, codec)
	opts.signer, opts.verifier = userclient.NewAuthClient("http://"+authAddr), gatewayclient.NewAuthClient("http://"+authAddr)
	opts.epochs, opts.messages, opts.reuseGrace = memstore.NewEpochs(), inbox.mailer(), time.Minute

	(&socialEnv{t: t}).serve(authAddr, authMux)
	base := newSocialEnv(t, opts)
	n := time.Now().UnixNano()
	e := &localEnv{
		socialEnv: base, inbox: inbox, verify: opts.verifier, users: gatewayclient.NewUserClients(base.userURL),
		subnet: fmt.Sprintf("2001:db8:%x", 0x1000+(n>>12)&0xefff),
	}
	t.Cleanup(e.deleteKernelRows)
	return e
}

// deleteKernelRows 只删本用例留在内核表里的: 键里都有它的标记或它的网段。
func (e *localEnv) deleteKernelRows() {
	for _, like := range []string{"%" + e.tag + "%", "%" + e.subnet + "%"} {
		// 键按字节比较, 而有的用例换着大小写提交
		e.db.Exec("DELETE FROM idp_local_counters WHERE LOWER(CONVERT(counter_key USING utf8mb4)) LIKE ?", like)
	}
	e.db.Exec("DELETE FROM idp_local_counters WHERE counter_key = ''") // 空的登录名
	e.db.Exec("DELETE FROM idp_local_codes WHERE subject LIKE ? OR payload LIKE ?", "%"+e.tag+"%", "%"+e.tag+"%")
	e.db.Exec("DELETE FROM admin_operations WHERE actor_id IN (SELECT id FROM users WHERE username LIKE ?)", e.tag+"%")
	e.db.Exec("DELETE FROM user_permissions WHERE user_id IN (SELECT id FROM users WHERE username LIKE ?)", e.tag+"%")
}

// name、email 本用例独有的用户名与邮箱。
func (e *localEnv) name(label string) string  { return e.tag + label }
func (e *localEnv) email(label string) string { return e.tag + label + "@example.test" }

// account 直接插一个本地账号 (旧的 bcrypt 口令), 省去走一遍注册。change 改行里的别的列。
func (e *localEnv) account(label string, change ...func(*model.User)) model.User {
	e.t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(goodPassword), bcrypt.MinCost)
	if err != nil {
		e.t.Fatal(err)
	}
	stored, email := string(hash), e.email(label)
	u := model.User{
		ID: binuuid.MustNew(), Username: e.name(label), Kind: model.KindLocal, Status: model.StatusActive,
		PasswordHash: &stored, Email: &email, EmailVerified: true, DisplayName: label,
	}
	for _, f := range change {
		f(&u)
	}
	if err := e.db.Create(&u).Error; err != nil {
		e.t.Fatal(err)
	}
	return u
}

func (e *localEnv) userByName(username string) model.User {
	e.t.Helper()
	var u model.User
	if err := e.db.Take(&u, "username = ?", username).Error; err != nil {
		e.t.Fatal(err)
	}
	return u
}

// ============ 设备 ============

// publicHost 请求打的地址 (Host 头): 与线上一样不是本机, 网关种的就是线上那种 cookie。
const publicHost = "api.example.test"

// device 一台设备: 有自己的来源地址、登录态与浏览器里存着的设备凭据 (像浏览器那样, 收到就存、之后每次都带)。
type device struct {
	e        *localEnv
	address  string
	language string
	signedInTokens
	credentials string // cookie __Host-geass_device 的值
}

type signedInTokens struct{ access, refresh string }

// device 第 n 个网络里的一台设备。
func (e *localEnv) device(n int) *device {
	return &device{e: e, address: fmt.Sprintf("%s::%x", e.subnetOf(n), n+1)}
}

// subnetOf 第 n 个 /64。
func (e *localEnv) subnetOf(n int) string { return fmt.Sprintf("%s:%x", e.subnet, n) }

// answer 一次请求的回答。
type answer struct {
	status int
	header http.Header
	body   []byte
}

func (a answer) into(t *testing.T, out any) {
	t.Helper()
	if err := json.Unmarshal(a.body, out); err != nil {
		t.Fatalf("回答不是合法 JSON (%d): %s", a.status, a.body)
	}
}

// failure 出错的回答; reason 没有时是空串。
func (a answer) failure(t *testing.T) (gatewayapi.Error, string) {
	t.Helper()
	var out gatewayapi.Error
	a.into(t, &out)
	if out.Reason == nil {
		return out, ""
	}
	return out, *out.Reason
}

// expect 断言状态码与原因码。
func (a answer) expect(t *testing.T, step string, status int, reason string) gatewayapi.Error {
	t.Helper()
	if a.status < 300 {
		if status != a.status {
			t.Fatalf("%s: 得到 %d, 期望 %d %s", step, a.status, status, reason)
		}
		return gatewayapi.Error{}
	}
	out, got := a.failure(t)
	if a.status != status || got != reason {
		t.Fatalf("%s: 得到 %d %q (%s), 期望 %d %q", step, a.status, got, a.body, status, reason)
	}
	return out
}

func (d *device) call(method, path string, in any) answer {
	d.e.t.Helper()
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			d.e.t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, d.e.gatewayURL+path, body)
	if err != nil {
		d.e.t.Fatal(err)
	}
	req.Host = publicHost
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("CF-Connecting-IP", d.address)
	if d.credentials != "" {
		req.Header.Set("Cookie", deviceCookie+"="+d.credentials)
	}
	req.Header.Set("User-Agent", browserUA)
	if d.language != "" {
		req.Header.Set("Accept-Language", d.language)
	}
	if d.access != "" {
		req.Header.Set("Authorization", "Bearer "+d.access)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		d.e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		d.e.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.Name == deviceCookie {
			d.credentials = c.Value
		}
	}
	return answer{resp.StatusCode, resp.Header, raw}
}

// deviceCookie 线上存设备凭据的 cookie 名。
const deviceCookie = "__Host-geass_device"

// adopt 换上回答里带的新登录; 没带就失败。
func (d *device) adopt(session *gatewayapi.AuthResult) {
	d.e.t.Helper()
	if session == nil || session.AccessToken == "" || session.RefreshToken == "" {
		d.e.t.Fatal("回答里没有这台设备的新登录")
	}
	d.signedInTokens = signedInTokens{session.AccessToken, session.RefreshToken}
}

// passwordSet 设好密码的回答 (找回、凭设定码): 换上新登录。
func (d *device) passwordSet(a answer) gatewayapi.PasswordSetResult {
	d.e.t.Helper()
	var out gatewayapi.PasswordSetResult
	a.into(d.e.t, &out)
	if out.SignInAgain {
		d.e.t.Fatalf("设好了密码却没登录上: %s", a.body)
	}
	d.adopt(out.Session)
	return out
}

type fields map[string]string

// login 口令登录; 成功时存下令牌。
func (d *device) login(username, password string) answer {
	d.e.t.Helper()
	d.signedInTokens = signedInTokens{}
	a := d.call(http.MethodPost, "/api/auth/login", fields{"username": username, "password": password})
	if a.status == http.StatusOK {
		var out gatewayapi.AuthResult
		a.into(d.e.t, &out)
		d.signedInTokens = signedInTokens{out.AccessToken, out.RefreshToken}
	}
	return a
}

func (d *device) mustLogin(username, password string) *device {
	d.e.t.Helper()
	d.login(username, password).expect(d.e.t, "登录", http.StatusOK, "")
	return d
}

// refresh 续期; 成功时换上新令牌。
func (d *device) renew() answer {
	d.e.t.Helper()
	a := d.call(http.MethodPost, "/api/auth/refresh", fields{"refreshToken": d.signedInTokens.refresh})
	if a.status == http.StatusOK {
		var out gatewayapi.RefreshResult
		a.into(d.e.t, &out)
		d.signedInTokens = signedInTokens{out.AccessToken, out.RefreshToken}
	}
	return a
}

// use 用访问令牌发一个要登录的请求, 返回状态码。
func (d *device) use() int {
	d.e.t.Helper()
	return d.call(http.MethodGet, "/api/auth/sessions", nil).status
}

// mustWork 这台设备现在的令牌立刻能用、也立刻续得了期, 续出来的照样能用。
func (d *device) mustWork(step string) {
	d.e.t.Helper()
	if status := d.use(); status != http.StatusOK {
		d.e.t.Errorf("%s: 立刻发请求得到 %d", step, status)
	}
	d.renew().expect(d.e.t, step+": 立刻续期", http.StatusOK, "")
	if status := d.use(); status != http.StatusOK {
		d.e.t.Errorf("%s: 续期之后发请求得到 %d", step, status)
	}
}

// mustBeOut 这台设备下一次请求就失效, 也续不了期。
func (d *device) mustBeOut(step string) {
	d.e.t.Helper()
	if status := d.use(); status != http.StatusUnauthorized {
		d.e.t.Errorf("%s: 下一次请求应失效, 得到 %d", step, status)
	}
	if a := d.renew(); a.status != http.StatusUnauthorized {
		d.e.t.Errorf("%s: 应续不了期, 得到 %d %s", step, a.status, a.body)
	}
}

// ============ 直接调 user 服务 (带上网关会注入的身份) ============

// asDevice 照网关的做法带上这台设备的用户编号与会话编号。
func asDevice[T any](d *device, msg *T) *connect.Request[T] {
	d.e.t.Helper()
	verified, err := d.e.verify.Verify(context.Background(), d.access)
	if err != nil {
		d.e.t.Fatalf("这台设备没有能用的令牌: %v", err)
	}
	req := connect.NewRequest(msg)
	req.Header().Set(identity.HeaderUserID, verified.Claims.GetUserId())
	req.Header().Set(identity.HeaderSessionID, verified.Claims.GetSessionId())
	return req
}

func (d *device) startPasswordChange() answer {
	return d.call(http.MethodPost, "/api/v2/me/password/start", nil)
}

// passwordChangeCode 走改密的第一步, 从收到的信里取出验证码。
func (d *device) passwordChangeCode() string {
	d.e.t.Helper()
	d.startPasswordChange().expect(d.e.t, "改密发码", http.StatusNoContent, "")
	return d.e.inbox.next().code(d.e.t)
}

// changePassword 改密的第二步; 成功时这台也退出: 回答里没有新的登录 (手里旧的令牌还留着, 用来验它失效了)。
func (d *device) changePassword(code, next string) answer {
	d.e.t.Helper()
	a := d.call(http.MethodPost, "/api/v2/me/password", fields{"code": code, "newPassword": next})
	if a.status == http.StatusOK {
		var out gatewayapi.PasswordSetResult
		a.into(d.e.t, &out)
		if out.Session != nil || !out.SignInAgain {
			d.e.t.Error("改密的回答里不该有新的登录, 应请人重新登录")
		}
	}
	return a
}

// reauth 近期认证。
func (d *device) reauth(password string) answer {
	return d.call(http.MethodPost, "/api/v2/me/reauth", fields{"password": password})
}

func (d *device) startEmailChange(to string) answer {
	return d.call(http.MethodPost, "/api/v2/me/email/start", fields{"email": to})
}

// admin 一个能登录的管理员, 返回他登录好的设备。
func (e *localEnv) admin() *device {
	e.t.Helper()
	boss := e.account("boss")
	if err := e.db.Exec("INSERT INTO user_permissions (user_id, permission, granted_at) VALUES (?, 'user:manage', NOW())", boss.ID).Error; err != nil {
		e.t.Fatal(err)
	}
	return e.device(0xad).mustLogin(boss.Username, goodPassword)
}

func (e *localEnv) mustExec(query string, args ...any) {
	e.t.Helper()
	if err := e.db.Exec(query, args...).Error; err != nil {
		e.t.Fatal(err)
	}
}

func (e *localEnv) logged(event string) []string {
	var out []string
	for _, line := range strings.Split(e.logs.String(), "\n") {
		if strings.Contains(line, `"event":"`+event+`"`) {
			out = append(out, line)
		}
	}
	return out
}
