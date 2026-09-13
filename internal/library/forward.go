package library

import (
	"context"

	"connectrpc.com/connect"
)

// 调用者身份的透传。
//
// # ⛔⛔ 为什么必须有这个
//
// library 会转调 history 与 favorite, 而那两个服务【从 metadata 取 user_id】
// (x-user-id header), 不从请求体取。library 收到的 header 不会自动跟着
// 出站请求走 —— 不显式透传的话, 下游收到的是"缺少 x-user-id", 于是:
//
//	· 案头的"更新了"永远算不出已看集数 (WatchedEpisodes 报错 → 当作 0)
//	· auto 片单"我的收藏"永远是空的
//
// ⚠️ 两个症状都是【安静的】: 页面照常渲染, 只是内容不对。
//
// ⛔ 不要改成"把 user_id 放进请求体" —— 那样下游就有两个身份来源
// (body 与 metadata), 而两个来源必然有一天不一致, 那是一个越权入口。
type forwardKey struct{}

// WithCallerID 把调用者 id 的【原始字符串形式】存进 ctx。
//
// ⚠️ 存字符串而不是 binuuid.ID: 下游收的是 header, 而 UUID 的字符串形式
// 才是服务间契约 (存储层用 BINARY(16) 是存储层的决定)。
func WithCallerID(ctx context.Context, raw string) context.Context {
	if raw == "" {
		return ctx
	}
	return context.WithValue(ctx, forwardKey{}, raw)
}

// CallerID 取回调用者 id。取不到返回空串 —— 调用方据此【不设置】header,
// 让下游按缺失拒绝, ⛔ 而不是设置一个空 header 让下游去解析空串。
func CallerID(ctx context.Context) string {
	s, _ := ctx.Value(forwardKey{}).(string)
	return s
}

// CallerInterceptor 把调用者 id 存进【每一个】RPC 的 ctx。
//
// # ⛔⛔ 为什么必须是拦截器, 而不是各 handler 自己调
//
// 2026-09-10 实测踩到: 原本是每个 handler 自己调一个 callerCtx() 助手,
// 而 12 个 handler 里【只加了 2 个】。GetCollection 漏了 ⇒
// GET /me/collections/-1 (内置片单"我的收藏") 要转调 favorite 服务, 拿不到身份,
// 下游返回 Unauthenticated, 被错误映射吞成 **HTTP 500**。
//
// ⚠️ 最讽刺的是: 那个助手的注释里就写着"⛔ 每个 handler 都要走它 ——
// 漏掉的那个会静默地拿不到下游数据"。**写了警告的人就是漏掉它的人。**
//
// ⭐ 教训不是"下次记得", 而是【靠纪律保证的不变量迟早会破】。
// 拦截器让"每个 RPC 都带上身份"变成结构保证: 新加的 handler 自动就有,
// ⛔ 没有可以忘记的地方。
func CallerInterceptor() connect.UnaryInterceptorFunc {
	return connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			return next(WithCallerID(ctx, req.Header().Get(MetadataKeyUserID)), req)
		}
	})
}
