package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"time"

	"github.com/bukahou/geass/internal/gateway/shared"
	"github.com/bukahou/geass/internal/loginreturn"
	"github.com/bukahou/geass/pkg/identity"
	otelx "github.com/bukahou/geass/pkg/otel"
)

// forwardTimeout 转发一次最多等多久。回调里 user 服务要去上游换码 (上游自己另有时限), 比普通调用长;
// 必须短于网关的请求时限 (GEASS_GATEWAY_REQUEST_TIMEOUT, 默认 30 秒), 否则来不及把人送回去。
const forwardTimeout = 20 * time.Second

// forwardedHeaders 转发时带给 user 服务的请求头, 只带这几个 (⛔ 不照单全收: 内部头是网关注入的才可信)。
// 往返状态在 cookie 里; User-Agent 用来给登录设备起名。来源地址另外写 (identity.HeaderClientIP)。
var forwardedHeaders = []string{"Cookie", "User-Agent"}

// SocialLoginForwarder 把第三方登录的三个浏览器地址原样转给 user 服务:
// 路径、查询串、Set-Cookie、302 都不动, 不跟随跳转 —— 动了任何一样, 往返状态就对不上。
//
// 这三个地址的正常回答只有跳转。别的一律 (超时、断线、user 服务出错) 换成「暂时不可用」的跳转送回发起方,
// 不让浏览器停在一个报错页上。
type SocialLoginForwarder struct {
	target          *url.URL
	frontendBaseURL string
	transport       http.RoundTripper
	timeout         time.Duration
}

// NewSocialLoginForwarder 构造。userURL 是 user 服务在集群里的地址; frontendBaseURL 只在转发失败时用来送人回去。
func NewSocialLoginForwarder(userURL, frontendBaseURL string) (*SocialLoginForwarder, error) {
	target, err := url.Parse(userURL)
	if err != nil || target.Host == "" {
		return nil, fmt.Errorf("user 服务的地址 %q 不合法", userURL)
	}
	return &SocialLoginForwarder{
		target: target, frontendBaseURL: frontendBaseURL,
		// ⛔ 不用普通的出站 client: 它的 span 上带着整个地址, 授权码就进了追踪
		transport: otelx.NewForwardingTransport(), timeout: forwardTimeout,
	}, nil
}

// Register 挂上三个地址: 固定入口、出发、回调。只有这三个。
func (f *SocialLoginForwarder) Register(mux *http.ServeMux) {
	// 出发的两个地址带着 next, 转发失败时送得回发起方; 回调上没有 (它在 cookie 里, 只有 user 服务读得到)。
	// ⛔ 回调上的 next 不能认: 那不是我们放上去的
	departure := f.proxy(func(r *http.Request) string {
		if next := r.URL.Query().Get("next"); loginreturn.SafeNext(next) {
			return next
		}
		return ""
	})
	callback := f.proxy(func(*http.Request) string { return "" })
	mux.Handle("GET /api/auth/oidc/start", departure)
	mux.Handle("GET /api/auth/federation/{provider}/start", departure)
	mux.Handle("GET /api/auth/federation/{provider}/callback", callback)
}

// errNotRedirect user 服务的回答不是跳转。
var errNotRedirect = errors.New("第三方登录的回答不是跳转")

func (f *SocialLoginForwarder) proxy(nextOf func(*http.Request) string) http.Handler {
	proxy := &httputil.ReverseProxy{
		Transport: f.transport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(f.target)
			// ReverseProxy 会先「整理」查询串 (丢掉它认为不合法的参数), 这里换回原样的
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery
			pr.Out.Header = headersToForward(pr.In)
		},
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode < http.StatusMultipleChoices || resp.StatusCode >= http.StatusBadRequest {
				return fmt.Errorf("%w (状态码 %d)", errNotRedirect, resp.StatusCode)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// ⛔ 只记路径: 查询串里有授权码。调用方自己走了不是故障
			if !errors.Is(r.Context().Err(), context.Canceled) {
				slog.WarnContext(r.Context(), "第三方登录转发失败", "path", r.URL.Path, "err", err)
			}
			http.Redirect(w, r, loginreturn.FailureURL(f.frontendBaseURL, loginreturn.ReasonUpstream, nextOf(r)), http.StatusFound)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), f.timeout)
		defer cancel()
		proxy.ServeHTTP(w, r.WithContext(ctx))
	})
}

// headersToForward 从头拼一份请求头, 不在原来那份上删: 漏删一个, 浏览器伪造的内部头就过去了。
func headersToForward(in *http.Request) http.Header {
	out := http.Header{}
	for _, name := range forwardedHeaders {
		if values := in.Header.Values(name); len(values) > 0 {
			out[http.CanonicalHeaderKey(name)] = slices.Clone(values)
		}
	}
	if ip := shared.ClientIPOfRequest(in.Context(), in); ip != "" {
		out.Set(identity.HeaderClientIP, ip)
	}
	return out
}
