package middleware

import (
	"context"
	"net/http"
	"time"
)

// NewRequestLimits 是网关最外层的限量: 请求体上限 + 每个请求的处理时限,
// 在 CORS 与验签之前生效 (先限量、再鉴权、再做事)。
//
//   - 声明的 Content-Length 超过上限: 直接 413, ⛔ 不读 body、不走后面的验签
//   - 长度未知 (chunked) 或谎报: MaxBytesReader 读到上限即报错, handler 解析失败
//   - 时限: 请求的 ctx 带截止时间, 下游 RPC 与数据库调用随之取消
func NewRequestLimits(maxBody int64, perRequest time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > maxBody {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_, _ = w.Write([]byte(`{"code":"payload_too_large","message":"请求体过大"}`))
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
			ctx, cancel := context.WithTimeout(r.Context(), perRequest)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
