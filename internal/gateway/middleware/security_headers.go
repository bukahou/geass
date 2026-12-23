package middleware

import "net/http"

// SecurityHeaders 给网关的每个响应加同一组头。放在最外层、在调用 next 之前设:
// 限量 (413)、CORS 预检、验签 (401 / 403)、路由表 (404)、处理出错 (500) 的响应都带上。
//
//   - nosniff: 浏览器按声明的类型处理, 不去猜
//   - noindex: 接口的 JSON 不进搜索引擎
//   - no-referrer: 第三方登录的跳转里, 回调地址带着一次性凭证, 不随 Referer 发给下一站
//   - DENY: 接口没有要嵌进框架的页面
//
// ⚠️ 与网页自己的那组 (web/next.config.ts) 取值不同是有意的: 网页之间跳转要保留来源, 接口不用。
// 健康检查由 pkg/server 挂在更外面, 不经过这里。
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Robots-Tag", "noindex, nofollow")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
