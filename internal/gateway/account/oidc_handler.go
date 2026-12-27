// oidc_handler.go: 第三方登录 (akasha) 的两个浏览器端点。
//
// 它们与本包其余端点不同 —— 那些是 JSON API, 这两个是【浏览器导航】:
// 用户点击 → 302 去 akasha → 转一圈回来 → 302 去前端。全程没有 XHR。
package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bukahou/akasha/pkg/oidcrp"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/loginreturn"
)

// OIDCConfig 构造第三方登录端点所需的配置。
type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	CookieSecret string
	CookieSecure bool
	// FrontendBaseURL 登录完成后把浏览器送回哪个前端。
	FrontendBaseURL string
}

// Enabled 四项必填全都有值才算配置完整。
//
// 部分配置视为未启用而非报错: 开发环境常常只跑后端不接 akasha,
// 那时缺配置是正常状态, 不该让整个网关起不来。
func (c OIDCConfig) Enabled() bool {
	return c.Issuer != "" && c.ClientID != "" && c.ClientSecret != "" && c.CookieSecret != ""
}

// initRetryInterval 初始化失败后的最小重试间隔。
//
// akasha 不可达时每个请求都去拉一次 discovery, 会在它恢复前把重试打成一场
// 小型压测。几秒的滞后换来的是"它一起来就自动可用", 不需要重启 geass。
const initRetryInterval = 15 * time.Second

// isNative / safeNext 判据与跳回地址的形状都在 loginreturn (与用户服务共用一份)。
func isNative(next string) bool { return loginreturn.IsNative(next) }
func safeNext(next string) bool { return loginreturn.SafeNext(next) }

// OIDCHandler 挂载 /api/auth/oidc/{start,callback}。
//
// # flow 是【懒初始化】的
//
// 构造时会试着拉一次 akasha 的 discovery, 但【拉不到不算失败】——
// 那只说明 akasha 此刻不可用, 而 geass 必须能独立运行:
// akasha 在这个系统里是"登录页上的一个额外按钮", 不是 geass 的依赖。
//
// 让 geass 因为 akasha 没起就退出, 等于把一个可选增强变成了硬依赖 ——
// 那时受影响的不是"第三方登录不能用", 而是整个站点起不来。
type OIDCHandler struct {
	mu   sync.Mutex
	flow *oidcrp.Flow
	// lastAttempt 上次尝试初始化的时刻, 用于限流重试。
	lastAttempt time.Time

	cfg      OIDCConfig
	user     *client.UserClients
	svc      *OIDCService
	frontend string
	logger   *slog.Logger
}

// NewOIDCHandler 构造。
//
// 会【尝试】拉取 akasha 的 discovery 文档, 但拉不到只记一条 WARN 并继续 ——
// 之后每次请求会重试 (有最小间隔), akasha 一起来就自动可用, 不需要重启 geass。
//
// 这个函数因此【不返回 error】: 没有任何理由让 geass 起不来。
func NewOIDCHandler(ctx context.Context, cfg OIDCConfig, user *client.UserClients, logger *slog.Logger) *OIDCHandler {
	if logger == nil {
		logger = slog.Default()
	}
	h := &OIDCHandler{
		cfg:      cfg,
		user:     user,
		svc:      NewOIDCService(user),
		frontend: strings.TrimRight(cfg.FrontendBaseURL, "/"),
		logger:   logger,
	}
	// 启动时先试一次 —— 配置写错 (issuer 打错字、client_id 不存在) 应当在
	// 启动日志里立刻可见, 而不是等第一个用户来点登录。只是它【不阻断启动】。
	if err := h.ensureFlow(ctx); err != nil {
		logger.Warn("akasha 第三方登录暂不可用, 将在请求时重试",
			"issuer", cfg.Issuer, "err", err)
	} else {
		logger.Info("akasha 第三方登录已就绪", "issuer", cfg.Issuer)
	}
	return h
}

// ensureFlow 确保 flow 已初始化; 已就绪则直接返回。
//
// 失败时按 initRetryInterval 限流, 免得 akasha 不可用期间每个请求都去拉一次
// discovery —— 那会在它恢复前把重试打成一场小型压测。
func (h *OIDCHandler) ensureFlow(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.flow != nil {
		return nil
	}
	if time.Since(h.lastAttempt) < initRetryInterval {
		return errors.New("akasha 暂不可用, 稍后重试")
	}
	h.lastAttempt = time.Now()

	flow, err := h.newFlow(ctx)
	if err != nil {
		return err
	}
	h.flow = flow
	h.logger.InfoContext(ctx, "akasha 第三方登录已就绪", "issuer", h.cfg.Issuer)
	return nil
}

func (h *OIDCHandler) newFlow(ctx context.Context) (*oidcrp.Flow, error) {
	cfg := h.cfg
	flow, err := oidcrp.New(ctx, oidcrp.Config{
		IssuerURL:    cfg.Issuer,
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		RedirectURL:  cfg.RedirectURL,
		// akasha 按 scope 分发 claims —— 只写 openid 会拿到一个除了 sub
		// 什么都没有的 id_token, 建号时连昵称和邮箱都没有
		Scopes:       []string{"openid", "email", "profile"},
		CookieSecret: cfg.CookieSecret,
		CookiePrefix: "geass_oidc_",
		CookiePath:   "/api/auth/oidc/",
		CookieSecure: cfg.CookieSecure,
		Logger:       h.logger,

		OnAuthenticated: h.onAuthenticated,
		OnError:         h.onError,
		SafeNext:        safeNext,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化 akasha 登录流程失败: %w", err)
	}
	return flow, nil
}

// Register 挂载到 mux。
//
// 走裸 mux 而非 OpenAPI 生成的 handler: 这两个端点的响应是 302 + Set-Cookie,
// 而 oapi-codegen 的类型化 handler 是为 JSON 设计的。规格里仍然登记了它们
// (见 gateway.yaml), 只是实现绕开生成层。
func (h *OIDCHandler) Register(mux *http.ServeMux) {
	// 包一层懒初始化 —— 端点【总是】注册, 即使 akasha 此刻不可达。
	// 否则 akasha 起晚一步, geass 就得重启才能认出它。
	mux.HandleFunc("GET /api/auth/oidc/start", h.withFlow(func(f *oidcrp.Flow) http.HandlerFunc { return f.Start }))
	mux.HandleFunc("GET /api/auth/oidc/callback", h.withFlow(func(f *oidcrp.Flow) http.HandlerFunc { return f.Callback }))
}

// withFlow 请求到来时确保 flow 可用; 不可用则回一个明确的失败页而非 500。
func (h *OIDCHandler) withFlow(pick func(*oidcrp.Flow) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h.ensureFlow(r.Context()); err != nil {
			h.logger.WarnContext(r.Context(), "akasha 第三方登录不可用", "err", err)
			// 送回发起方并给出原因码 —— 用户看到"第三方登录暂不可用",
			// 而不是一个白页或 500。密码登录不受任何影响。
			//
			// ⚠️ 这条路径上 flow 还没建起来, next 只能从 query 现取 ——
			// 那是【攻击者可控】的原始输入, 必须先过 safeNext 才能当作
			// 重定向目标。oidcrp 内部的调用点已经校验过, 这里没有。
			next := r.URL.Query().Get("next")
			if !safeNext(next) {
				next = ""
			}
			h.onError(w, r, oidcrp.ReasonUpstream, next)
			return
		}
		h.mu.Lock()
		f := h.flow
		h.mu.Unlock()
		pick(f)(w, r)
	}
}

// onAuthenticated akasha 那边验完了, 换成 geass 自己的 token 并送回前端。
//
// # 这就是"换票"那一下
//
// akasha 的 id_token 到此为止 —— 它只用来证明"这个人是谁", 证明完就丢弃。
// 之后用户手上拿的、网关认的, 全是 geass 自己签的 token。
func (h *OIDCHandler) onAuthenticated(w http.ResponseWriter, r *http.Request, res oidcrp.Result) (string, error) {
	login, err := h.svc.Exchange(r.Context(), r, res.Identity)
	if err != nil {
		return "", err
	}
	return h.frontendCallbackURL(login, res.Next), nil
}

// frontendCallbackURL 把 token 以 URL fragment 的形式交给前端 (形状与理由见 loginreturn.SuccessURL)。
func (h *OIDCHandler) frontendCallbackURL(login *userv1.LoginResponse, next string) string {
	tokens := loginreturn.Tokens{Access: login.GetAccessToken(), Refresh: login.GetRefreshToken()}
	if exp := login.GetAccessExpiresAt(); exp != nil {
		tokens.AccessExpiresAt = exp.AsTime()
	}
	return loginreturn.SuccessURL(h.frontend, tokens, next)
}

// onError 登录失败时把人送回发起方, 只带原因码。
func (h *OIDCHandler) onError(w http.ResponseWriter, r *http.Request, reason, next string) {
	http.Redirect(w, r, loginreturn.FailureURL(h.frontend, loginreturn.Reason(reason), next), http.StatusFound)
}
