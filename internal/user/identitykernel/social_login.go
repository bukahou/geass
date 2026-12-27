// Package identitykernel 把 akasha 的身份内核 (pkg/idp) 装配进用户服务。
//
// 内核管规则: 跳去上游、核对回调、第一次登录自动建号、刷新资料。它不给页面、不管会话、不签令牌 —— 这些由本包接到
// geass 自己的那一套上: 账号存在哪 (repository.NewSocialAccountStore)、登录成功之后怎么建会话 (service)、
// 把浏览器送回哪里 (loginreturn)、事件怎么落日志 (events.go)。
package identitykernel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/federation"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/sociallogin"

	"github.com/bukahou/geass/internal/loginreturn"
	"github.com/bukahou/geass/internal/user/service"
	"github.com/bukahou/geass/pkg/identity"
)

const (
	// mount 内核的两个端点挂在哪个前缀下: <mount>/federation/<上游名>/start 与 …/callback。
	// ⚠️ 上游那边登记的回调地址由它推出, 改了要同时去上游改; 网关按同样的路径转发 (gateway/account 的 social_forward.go)。
	mount = "/api/auth"
	// startPath 固定的登录入口。网页与 iOS 只认这一个地址, 换上游时它不变。
	startPath = mount + "/oidc/start"

	// cookiePrefix 往返状态 cookie 名的前缀
	cookiePrefix = "geass_fed_"
	// secretLabel 从根密钥派生往返 cookie 的密钥时用的用途标签。⚠️ 改它等于换密钥: 正在途中的登录全部作废
	secretLabel = "social-login"

	// warmUpLimit 启动时等上游发现文档的时限; 取不到照常启动, 后台接着取
	warmUpLimit = 3 * time.Second
)

// GoogleUpstream Google 上游。身份行的 provider 列存的就是它的名字 (google)。
func GoogleUpstream(clientID, clientSecret string) federation.OIDCUpstream {
	upstream := federation.Google(clientID, clientSecret)
	upstream.CookiePrefix = cookiePrefix
	return upstream
}

// SocialConfig 第三方登录要的配置。
type SocialConfig struct {
	// PublicURL 浏览器看到的接口地址 (网关的对外地址), ⛔ 不是用户服务自己的: 给上游登记的回调地址由它推出
	PublicURL string
	// FrontendBaseURL 登录结束后把浏览器送回哪个网站
	FrontendBaseURL string
	// RootSecret 登录相关密钥的根, 至少 32 字节; 这里只用它派生往返 cookie 的那一把
	RootSecret string
	// Upstream 用哪个上游 (GoogleUpstream)
	Upstream federation.OIDCUpstream
	// Admission 谁能建号, 与本地注册是同一份
	Admission Admission
}

// SessionStarter 上游登录成功之后建会话、签令牌、记登录 (service.AuthService 满足)。
type SessionStarter interface {
	StartUpstreamSession(ctx context.Context, input service.UpstreamSessionInput) (*service.LoginResult, error)
}

// SocialLogin 装配好的第三方登录: 固定入口与内核的两个端点。
type SocialLogin struct {
	kernel          *sociallogin.SocialLogin
	upstream        string
	frontendBaseURL string
	sessions        SessionStarter
}

// NewSocialLogin 校验配置并装配, 不访问网络。
func NewSocialLogin(cfg SocialConfig, accounts account.Store, sessions SessionStarter) (*SocialLogin, error) {
	// ⛔ 准入没给时内核当成「都准」, 所以在这里就拒绝
	if sessions == nil || cfg.Admission.forKernel() == nil || cfg.FrontendBaseURL == "" {
		return nil, errors.New("第三方登录缺少会话、准入或前端地址")
	}
	secret, err := localaccount.DeriveKey([]byte(cfg.RootSecret), secretLabel)
	if err != nil {
		return nil, fmt.Errorf("派生往返 cookie 的密钥: %w", err)
	}
	s := &SocialLogin{upstream: cfg.Upstream.Name, frontendBaseURL: cfg.FrontendBaseURL, sessions: sessions}
	s.kernel, err = sociallogin.NewSocialLogin(sociallogin.Config{
		PublicURL: cfg.PublicURL,
		Mount:     mount,
		Secret:    string(secret),
		Upstreams: []federation.OIDCUpstream{cfg.Upstream},
		Accounts:  accounts,
		Policy: account.Policy{
			// 用户名一列必填, 所以照样给第三方账号起名
			Username: account.GenerateUsername,
			Admit:    cfg.Admission.forKernel(),
		},
		SafeNext:    loginreturn.SafeNext,
		AfterSignIn: s.afterSignIn,
		Failed:      s.failed,
		Pages:       failurePages{s},
		Events:      logEvent,
	})
	if err != nil {
		return nil, fmt.Errorf("装配第三方登录: %w", err)
	}
	return s, nil
}

// Register 挂上固定入口与内核的两个端点。
func (s *SocialLogin) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+startPath, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, s.kernel.StartURL(s.upstream, r.URL.Query().Get("next")), http.StatusFound)
	})
	s.kernel.Register(mux)
}

// Start 有时限地取一次上游的发现文档, 然后转到后台定期重取, 直到 ctx 取消。取不到照常返回:
// 上游或出站网络出问题不该让用户服务起不来, 这期间点登录会回到前端并说明暂时不可用。
func (s *SocialLogin) Start(ctx context.Context) {
	warmUp, cancel := context.WithTimeout(ctx, warmUpLimit)
	defer cancel()
	if err := s.kernel.DiscoverUpstream(warmUp, s.upstream); err != nil {
		slog.WarnContext(ctx, "第三方登录的上游暂时取不到, 后台继续取", "provider", s.upstream, "err", err)
	}
	// 就绪情况只写日志, ⛔ 不进健康检查: 上游出问题不该让用户服务被重启
	for _, check := range s.kernel.Readiness() {
		slog.InfoContext(ctx, "第三方登录就绪情况", "check", check.Name, "ready", check.Probe(ctx) == nil)
	}
	go s.kernel.Run(ctx)
}

// afterSignIn 内核核对完、账号可用之后: 建会话, 把令牌交给前端。
func (s *SocialLogin) afterSignIn(w http.ResponseWriter, r *http.Request, in federation.UpstreamSignIn) {
	login, err := s.sessions.StartUpstreamSession(r.Context(), service.UpstreamSessionInput{
		UserID: string(in.User.ID), Upstream: in.Upstream, AuthenticatedAt: in.At,
		ClientIP: r.Header.Get(identity.HeaderClientIP), UserAgent: r.UserAgent(),
	})
	if errors.Is(err, service.ErrUserBanned) {
		s.redirectFailure(w, r, loginreturn.ReasonBanned, in.Next)
		return
	}
	if err != nil {
		level := slog.LevelError
		if errors.Is(r.Context().Err(), context.Canceled) {
			level = slog.LevelInfo // 用户自己关掉了页面, 不是故障
		}
		slog.Log(r.Context(), level, "第三方登录建会话失败", "provider", in.Upstream, "err", err)
		s.redirectFailure(w, r, loginreturn.ReasonApplication, in.Next)
		return
	}
	http.Redirect(w, r, loginreturn.SuccessURL(s.frontendBaseURL, loginreturn.Tokens{
		Access: login.AccessToken, Refresh: login.RefreshToken, AccessExpiresAt: login.AccessExpiresAt,
	}, in.Next), http.StatusFound)
}

// failed 没成功: 按原因码送回发起方。
func (s *SocialLogin) failed(w http.ResponseWriter, r *http.Request, f federation.UpstreamFailure) {
	s.redirectFailure(w, r, reasonOf(f.Reason), f.Next)
}

func (s *SocialLogin) redirectFailure(w http.ResponseWriter, r *http.Request, reason loginreturn.Reason, next string) {
	http.Redirect(w, r, loginreturn.FailureURL(s.frontendBaseURL, reason, next), http.StatusFound)
}

// reasonOf 内核的原因码 → 给前端的原因码。没见过的按「本站出错」。
func reasonOf(kernelReason string) loginreturn.Reason {
	switch kernelReason {
	case federation.ReasonCancelled:
		return loginreturn.ReasonCancelled
	case federation.ReasonState:
		return loginreturn.ReasonState
	case federation.ReasonUpstream, federation.ReasonUnavailable:
		return loginreturn.ReasonUpstream
	case federation.ReasonBanned:
		return loginreturn.ReasonBanned
	case federation.ReasonNotAdmitted:
		return loginreturn.ReasonNotAdmitted
	default:
		return loginreturn.ReasonApplication
	}
}

// failurePages 内核要自己显示错误页的两种情况, 都改成送去网页的回调页 (那里有返回登录的按钮)。
type failurePages struct{ s *SocialLogin }

// UnknownProvider 地址里的上游名不认识 (旧链接、手改的地址)
func (p failurePages) UnknownProvider(w http.ResponseWriter, r *http.Request) {
	p.s.redirectFailure(w, r, loginreturn.ReasonState, "")
}

// ServerError 出发时本站出错
func (p failurePages) ServerError(w http.ResponseWriter, r *http.Request, _ string) {
	p.s.redirectFailure(w, r, loginreturn.ReasonApplication, "")
}

// RegisterDisabled 没配上游时挂的端点: 固定入口与往返端点都按「暂时不可用」送回发起方, 不让人看到 404。
// 连前端地址也没配时没有地方可送, 回 503 (网关会换成它自己的跳转)。
func RegisterDisabled(mux *http.ServeMux, frontendBaseURL string) {
	unavailable := func(w http.ResponseWriter, r *http.Request) {
		next := r.URL.Query().Get("next")
		if !loginreturn.SafeNext(next) {
			next = ""
		}
		if frontendBaseURL == "" && !loginreturn.IsNative(next) {
			http.Error(w, "第三方登录没有配置", http.StatusServiceUnavailable)
			return
		}
		http.Redirect(w, r, loginreturn.FailureURL(frontendBaseURL, loginreturn.ReasonUpstream, next), http.StatusFound)
	}
	mux.HandleFunc("GET "+startPath, unavailable)
	mux.HandleFunc("GET "+mount+"/federation/", unavailable)
}
