// oidc_handler.go: 第三方登录 (akasha) 的两个浏览器端点。
//
// 它们与本包其余端点不同 —— 那些是 JSON API, 这两个是【浏览器导航】:
// 用户点击 → 302 去 akasha → 转一圈回来 → 302 去前端。全程没有 XHR。
package account

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/internal/gateway/client"
	"github.com/bukahou/geass-v3/pkg/oidcrp"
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

// OIDCHandler 挂载 /api/auth/oidc/{start,callback}。
type OIDCHandler struct {
	flow     *oidcrp.Flow
	svc      *OIDCService
	frontend string
	logger   *slog.Logger
}

// NewOIDCHandler 构造。会拉取 akasha 的 discovery 文档 —— 配置错或对方不可达
// 时在这里就失败, 而不是等第一个用户来点登录。
func NewOIDCHandler(ctx context.Context, cfg OIDCConfig, user *client.UserClients, logger *slog.Logger) (*OIDCHandler, error) {
	if logger == nil {
		logger = slog.Default()
	}
	h := &OIDCHandler{
		svc:      NewOIDCService(user, logger),
		frontend: strings.TrimRight(cfg.FrontendBaseURL, "/"),
		logger:   logger,
	}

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
		Logger:       logger,

		OnAuthenticated: h.onAuthenticated,
		OnError:         h.onError,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化 akasha 登录流程失败: %w", err)
	}
	h.flow = flow
	return h, nil
}

// Register 挂载到 mux。
//
// 走裸 mux 而非 OpenAPI 生成的 handler: 这两个端点的响应是 302 + Set-Cookie,
// 而 oapi-codegen 的类型化 handler 是为 JSON 设计的。规格里仍然登记了它们
// (见 gateway.yaml), 只是实现绕开生成层。
func (h *OIDCHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/oidc/start", h.flow.Start)
	mux.HandleFunc("GET /api/auth/oidc/callback", h.flow.Callback)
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

// frontendCallbackURL 把 token 以 URL fragment 的形式交给前端。
//
// # 为什么是 fragment (#) 而不是 query (?)
//
// fragment 【永远不会发给服务器】—— 不进 access log、不进 Referer、
// 不进任何反向代理的记录。query 参数三样全占。
//
// # 已知代价
//
// 它会留在浏览器历史里。这个代价可以接受, 因为 geass 的 token 本来就存在
// localStorage —— 能读 location.hash 的代码, 恰好也是能读 localStorage 的
// 同一批代码。换句话说, 这里没有引入新的攻击面, 只是沿用既有的边界。
//
// 真正的加固是把整个应用迁到 HttpOnly cookie, 那是独立的一件事。
func (h *OIDCHandler) frontendCallbackURL(login *userv1.LoginResponse, next string) string {
	frag := url.Values{}
	frag.Set("access_token", login.GetAccessToken())
	frag.Set("refresh_token", login.GetRefreshToken())
	if exp := login.GetAccessExpiresAt(); exp != nil {
		// 给前端算 tokenExpiry 用; 秒数而非绝对时间, 免受客户端时钟偏差影响
		frag.Set("expires_in", fmt.Sprintf("%d", int64(time.Until(exp.AsTime()).Seconds())))
	}
	if next != "" {
		// next 已在 Start 那一刻过了 SafeNext 白名单, 这里原样带回给前端
		frag.Set("next", next)
	}
	return h.frontend + "/auth/callback#" + frag.Encode()
}

// onError 登录失败时把人送回前端的登录页, 只带【原因码】。
//
// 不传文案: 直接回显会让攻击者能构造一个带任意提示的链接
// (例如"账号异常, 请致电 XXX 解锁") 借可信域名行骗。文案由前端按白名单映射。
func (h *OIDCHandler) onError(w http.ResponseWriter, r *http.Request, reason string) {
	q := url.Values{}
	q.Set("oidc_error", reason)
	// 落在同一个回调页而不是 /login —— 前端的登录是一个 modal, 没有独立路由。
	// 同一个页面处理成功与失败两条路, 也省得再发明一个只显示错误的页面。
	http.Redirect(w, r, h.frontend+"/auth/callback?"+q.Encode(), http.StatusFound)
}
