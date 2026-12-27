package shared

import (
	"context"
	"net/http"
)

// 客户端请求头的 ctx 传递: 只有网关这一跳手里有原始 HTTP 头, 用得着它们的 user 服务隔着一次 RPC。
//
// ⚠️ 只用于【展示与选语言】(登录设备页的"Chrome · macOS"、信用哪种语言), ⛔ 不得用于任何安全判断 —— 客户端可以随意伪造。
type clientHeadersKey struct{}

type clientHeaders struct{ userAgent, acceptLanguage string }

// 截断上限: 这两个头没有长度约定, 防止异常长的头一路传下去。
const (
	userAgentMax      = 512
	acceptLanguageMax = 256
)

// WithClientHeaders 把请求的 User-Agent 与 Accept-Language 存进 ctx (超长截断)。
func WithClientHeaders(ctx context.Context, r *http.Request) context.Context {
	return context.WithValue(ctx, clientHeadersKey{}, clientHeaders{
		userAgent: truncate(r.UserAgent(), userAgentMax), acceptLanguage: truncate(r.Header.Get("Accept-Language"), acceptLanguageMax),
	})
}

// UserAgentFrom 取出 ctx 里的 User-Agent。取不到返回空串。
func UserAgentFrom(ctx context.Context) string {
	h, _ := ctx.Value(clientHeadersKey{}).(clientHeaders)
	return h.userAgent
}

// AcceptLanguageFrom 取出 ctx 里的 Accept-Language (原样)。取不到返回空串。
func AcceptLanguageFrom(ctx context.Context) string {
	h, _ := ctx.Value(clientHeadersKey{}).(clientHeaders)
	return h.acceptLanguage
}

func truncate(s string, limit int) string {
	if len(s) > limit {
		return s[:limit]
	}
	return s
}
