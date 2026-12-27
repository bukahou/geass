// Package authlimit 是登录相关接口的按来源限频率: 登录、注册两步、找回两步与凭设定码设密码、已登录的人确认本人、
// 第三方登录的出发, 各组单独计。
//
// 为什么在网关做: 核对口令很贵 (每次占满一个核几十毫秒、近二十 MiB 内存), 同时能算的个数有限; 一个来源狂发登录,
// 所有人的登录都要排队。下游的登录防护数的是「错了几次」, 管不到「发得多快」, 而且要先走到下游才数得着。
//
// ⛔ 续期、登出、第三方登录的回调不限: 限了会让已登录的人掉线, 或让登录停在半路。
package authlimit

import (
	"errors"
	"net/http"

	"connectrpc.com/connect"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/sourcelimit"
	"github.com/bukahou/geass/pkg/clientsource"
)

// Quotas 各组的额度, 按来源计 (IPv6 按 /64)。
type Quotas struct {
	// Login 口令登录; 已登录的人确认本人 (改密码的两步、近期认证) 额度相同, 另计
	Login sourcelimit.Quota
	// Registration 注册的两步合计
	Registration sourcelimit.Quota
	// Recovery 找回的两步与凭设定码设密码合计
	Recovery sourcelimit.Quota
	// SocialStart 第三方登录的固定入口与出发合计 (点一次登录经过两个地址)
	SocialStart sourcelimit.Quota
}

// errTooFrequent 交给网关统一的错误出口, 对外是 429; reason 与下游锁定、限量时的相同, 客户端一套处理。
var errTooFrequent = func() error {
	err := connect.NewError(connect.CodeResourceExhausted, errors.New("操作太频繁, 稍等一会儿再试"))
	if detail, derr := connect.NewErrorDetail(&userv1.AccountFailure{Reason: "throttled"}); derr == nil {
		err.AddDetail(detail)
	}
	return err
}()

// Middleware 返回限频率的中间件; 被拦的由 writeError (网关统一的错误出口) 回 429, 另带 Retry-After。
//
// ⭐ 用 ServeMux 认地址, 与真正处理请求的路由同一套匹配规则: 自己比对路径的话, 换一种写法 (多一个斜杠、
// 百分号编码) 就可能绕过去。没登记的地址与方法 (含跨域预检的 OPTIONS) 直接放行。
func Middleware(quotas Quotas, writeError func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	guarded := http.NewServeMux()
	for _, group := range []struct {
		name     string
		quota    sourcelimit.Quota
		patterns []string
	}{
		{"login", quotas.Login, []string{"POST /api/auth/login"}},
		{"registration", quotas.Registration, []string{"POST /api/auth/register/send-code", "POST /api/auth/register"}},
		{"recovery", quotas.Recovery, []string{"POST /api/auth/forgot-password", "POST /api/auth/reset-password", "POST /api/auth/setup-password"}},
		{"reverify", quotas.Login, []string{"POST /api/v2/me/password/start", "POST /api/v2/me/password", "POST /api/v2/me/reauth"}},
		{"social_start", quotas.SocialStart, []string{"GET /api/auth/oidc/start", "GET /api/auth/federation/{provider}/start"}},
	} {
		limiter := sourcelimit.NewLimiter(group.quota, sourcelimit.Notes{
			Denied: "登录相关的请求过于频繁, 已拒绝", DeniedEvent: "auth.rate_limited",
			Unresolved: "取不到来源 IP, 登录相关的请求这段时间不限频率", UnresolvedEvent: "auth.rate_limit_source_unresolved",
			Attrs: []any{"group", group.name},
		})
		admission := admit{limiter}
		for _, pattern := range group.patterns {
			guarded.Handle(pattern, admission)
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handler, _ := guarded.Handler(r)
			if group, ok := handler.(admit); ok && !group.pass(w, r) {
				writeError(w, r, errTooFrequent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// admit 只用来认出请求属于哪一组, 不会真的被当成处理器调用。
type admit struct{ limiter *sourcelimit.Limiter }

func (admit) ServeHTTP(http.ResponseWriter, *http.Request) {}

// pass 记一次; 太频繁时写好 Retry-After 并返回 false。
func (a admit) pass(w http.ResponseWriter, r *http.Request) bool {
	source := ""
	if address, err := clientsource.Lookup(r); err == nil {
		source = clientsource.KeyOf(address)
	}
	wait := a.limiter.Admit(r.Context(), source)
	if wait > 0 {
		sourcelimit.SetRetryAfter(w.Header(), wait)
	}
	return wait <= 0
}
