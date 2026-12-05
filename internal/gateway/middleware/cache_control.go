package middleware

import "net/http"

// NewNoStoreForPrefixes 给命中前缀 (路径段边界, 同 hasAnyPrefix) 的响应加 Cache-Control: private, no-store。
//
// 用于可选登录的前缀: 同一个 URL 访客与登录用户 (有无 content:adult) 拿到的内容不同,
// 任何一层共享缓存 (CDN / 反向代理) 把它存下来, 就会把一个人的响应发给另一个人。
// 现在 CDN 对这些路径不缓存 —— 这一层是纵深防御, 不依赖 CDN 的配置一直如此。
//
// ⭐ 在调用 next 之前设置: 下游报错、验签中间件拒绝 (401 / 403) 的响应同样带上。
func NewNoStoreForPrefixes(prefixes []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hasAnyPrefix(r.URL.Path, prefixes) {
				w.Header().Set("Cache-Control", "private, no-store")
			}
			next.ServeHTTP(w, r)
		})
	}
}
