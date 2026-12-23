package shared

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/bukahou/gokit/localauth"
)

// 客户端真实来源 IP 的 ctx 传递。
//
// # 为什么在 gateway 解析
//
// 只有这一跳手里有原始的 HTTP 头。跑登录守卫的是 user 服务, 它隔着一次 RPC,
// 拿不到任何头 —— 所以解析必须在边缘做一次, 结果随请求传下去。
//
// # 为什么只认 CF-Connecting-IP
//
// ⛔ 刻意【不】回退到 X-Forwarded-For 或 RemoteAddr:
//   - XFF 是客户端可以随便写的头。拿它当限流键, 攻击者每次请求换一个值
//     就得到一个全新的计数桶 —— 限流形同虚设。
//   - 生产链路是 cloudflared → Gateway API → 本进程, 所以 RemoteAddr
//     永远是上一跳, 对所有外部请求都是同一个值。拿它当键会把全世界
//     折叠成一个桶, 到阈值后【所有人】一起被拒。
//
// 两种回退各自的失效方式相反, 但都让这个键失去意义。而"看起来有个来源 IP"
// 会让人以为限流在工作 —— 这比没有更危险。
//
// 登录历史与登录防护用的都是这同一个值: 同一列只放一种信任级别的来源。
type clientIPKey struct{}

// resolver 是解析策略。集中一处便于将来换部署形态 (例如不再经 Cloudflare)。
var resolver = localauth.TrustCloudflare()

// WithClientIP 解析真实来源 IP 并存进 ctx。
//
// ⚠️ 解析失败时存【空串】而不是报错 —— 下游据此降级 (关掉 IP 维度,
// 账号维度照常)。这个取舍的理由与代价见 localauth.ClientIPStrategy 的注释:
// 简言之, 客户端诱发不出这个状态, 所以降级不是一条可被利用的绕过;
// 但配错的部署会永久少一个控制面, 因此这里必须留下一条可告警的日志。
func WithClientIP(ctx context.Context, r *http.Request) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ClientIPOfRequest(ctx, r))
}

// ClientIPOfRequest 按同一个策略直接从请求解析来源 IP, 解析失败返回空串并留痕。
//
// 给不经过 strict 中间件的入口用 (第三方登录的回调挂在基础路由上, ctx 里没有解析结果)。
func ClientIPOfRequest(ctx context.Context, r *http.Request) string {
	ip, err := LookupClientIP(r)
	if err != nil {
		// ⚠️ WARN 而非 ERROR: 服务仍然可用, 但防护已降级。
		// ⛔ 也不能只用 Debug —— 那样这次损失在生产上就是完全不可见的。
		slog.WarnContext(ctx, "无法解析客户端来源 IP, 登录防护的 IP 维度已降级",
			"err", err, "path", r.URL.Path)
		return ""
	}
	return ip
}

// LookupClientIP 按同一个策略解析来源 IP, 不记日志; 给解析失败时有自己处置的调用方用。
func LookupClientIP(r *http.Request) (string, error) { return resolver.ClientIP(r) }

// ClientIPFrom 取出 ctx 里的来源 IP。取不到返回空串。
//
// ⚠️ 空串有两个来源, 且【调用方不必区分】: 中间件没跑过, 或解析失败。
// 两者的正确处置都是同一个 —— 降级。刻意不返回 (string, bool):
// 多出来的那个 bool 只会诱使调用方为"没跑过"写一条不同的分支,
// 而那条分支的正确行为与另一条完全一样。
func ClientIPFrom(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey{}).(string)
	return ip
}
