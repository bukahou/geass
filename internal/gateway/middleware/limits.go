package middleware

import (
	"context"
	"net/http"
	"time"
)

// BodyLimits 请求体上限 (字节), 按接口分两档。
type BodyLimits struct {
	// Ordinary 普通接口。最长的是填满的组合筛选, 十几 KB 以内。
	Ordinary int64
	// Admin 后台接口 (AdminPrefixes 之下): 改简介时一次带着原文与新文。
	Admin         int64
	AdminPrefixes []string
}

func (l BodyLimits) forPath(path string) int64 {
	if hasAnyPrefix(path, l.AdminPrefixes) {
		return l.Admin
	}
	return l.Ordinary
}

// NewRequestLimits 是网关最外层的限量: 请求体上限 + 每个请求的处理时限,
// 在 CORS 与验签之前生效 (先限量、再鉴权、再做事)。
//
//   - 声明的 Content-Length 超过上限: 直接 413, ⛔ 不读 body、不走后面的验签
//   - 长度未知 (chunked) 或谎报: MaxBytesReader 读到上限即报错, handler 解析失败
//   - 时限: 请求的 ctx 带截止时间, 下游 RPC 与数据库调用随之取消
func NewRequestLimits(body BodyLimits, perRequest time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			maxBody := body.forPath(r.URL.Path)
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
