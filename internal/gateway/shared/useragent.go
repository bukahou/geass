package shared

import (
	"context"
	"net/http"
)

// 客户端 User-Agent 的 ctx 传递 —— 与 WithClientIP 同一个理由: 只有 gateway 这一跳手里有原始 HTTP 头,
// 建会话的 user 服务隔着一次 RPC。
//
// ⚠️ 只用于【展示】(登录设备页的"Chrome · macOS"), ⛔ 不得用于任何安全判断 —— 客户端可以随意伪造。
type userAgentKey struct{}

// userAgentMax 截断上限: UA 没有长度约定, 防止异常长的头一路传进库里。
const userAgentMax = 512

// WithUserAgent 把请求的 User-Agent 存进 ctx (超长截断)。
func WithUserAgent(ctx context.Context, r *http.Request) context.Context {
	ua := r.UserAgent()
	if len(ua) > userAgentMax {
		ua = ua[:userAgentMax]
	}
	return context.WithValue(ctx, userAgentKey{}, ua)
}

// UserAgentFrom 取出 ctx 里的 User-Agent。取不到返回空串。
func UserAgentFrom(ctx context.Context) string {
	ua, _ := ctx.Value(userAgentKey{}).(string)
	return ua
}
