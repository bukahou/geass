package middleware

import (
	"net/http"

	"github.com/rs/cors"
)

// NewCORS 构造 CORS middleware。
//
// 关键配置:
//   - AllowedOrigins: 跟 env 配, 默认 * (开发期), 生产应限制到 geass.bukahou.com
//   - AllowedMethods: Connect-RPC 用 POST; REST BFF 还用 GET/PUT/PATCH/DELETE (如 admin 改权限是 PUT)
//   - AllowedHeaders: Connect 必需的 + Authorization + 自定义 metadata
//   - AllowCredentials: true (支持 cookie / Authorization)
//   - ExposedHeaders: X-Token-Expired (前端识别 token 是否过期, 跟 Java 一致), Retry-After (429 时过几秒再试)
func NewCORS(allowedOrigins []string) func(http.Handler) http.Handler {
	c := cors.New(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms"},
		AllowCredentials: true,
		ExposedHeaders:   []string{"X-Token-Expired", "Retry-After"},
		MaxAge:           86400, // 24h preflight 缓存
	})
	return c.Handler
}
