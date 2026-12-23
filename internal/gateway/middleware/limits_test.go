package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 超过上限的请求体: 声明了长度的直接 413 且不进后面的 handler; 长度未知的读到上限即报错。
// 阳性对照: 上限以内照常进 handler 并读到完整 body; handler 拿到的 ctx 带截止时间。
func TestRequestLimits(t *testing.T) {
	var reached bool
	var readErr error
	var hasDeadline bool
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		_, hasDeadline = r.Context().Deadline()
		_, readErr = io.ReadAll(r.Body)
	})
	h := NewRequestLimits(BodyLimits{Ordinary: 10, Admin: 10}, time.Second)(next)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/x", strings.NewReader(strings.Repeat("a", 11))))
	if rec.Code != http.StatusRequestEntityTooLarge || reached {
		t.Fatalf("声明长度超限应 413 且不进 handler, 实际 code=%d reached=%v", rec.Code, reached)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/x", strings.NewReader(strings.Repeat("a", 11)))
	req.ContentLength = -1 // 长度未知 (chunked)
	h.ServeHTTP(httptest.NewRecorder(), req)
	if !reached || readErr == nil {
		t.Fatalf("长度未知时读到上限应报错, 实际 reached=%v err=%v", reached, readErr)
	}

	reached, readErr = false, nil
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/x", strings.NewReader("hello")))
	if !reached || readErr != nil || !hasDeadline {
		t.Fatalf("上限以内应照常处理且带截止时间, 实际 reached=%v err=%v deadline=%v", reached, readErr, hasDeadline)
	}
}

// 两档上限按路径段分: 只有后台前缀之下的才用大的那一档, 名字相近的不算。
func TestRequestLimits_后台与普通接口分两档(t *testing.T) {
	h := NewRequestLimits(BodyLimits{Ordinary: 10, Admin: 100, AdminPrefixes: []string{"/api/admin", "/api/v2/admin"}}, time.Second)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.ReadAll(r.Body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
			}
		}))
	for _, c := range []struct {
		path string
		size int
		want int
	}{
		{"/api/v2/browse/anime/query", 10, http.StatusOK},
		{"/api/v2/browse/anime/query", 11, http.StatusRequestEntityTooLarge},
		{"/api/auth/login", 11, http.StatusRequestEntityTooLarge},
		{"/api/v2/admin/works", 100, http.StatusOK},
		{"/api/v2/admin/works", 101, http.StatusRequestEntityTooLarge},
		{"/api/admin/users", 100, http.StatusOK},
		{"/api/v2/administrator", 11, http.StatusRequestEntityTooLarge},
	} {
		for _, declared := range []bool{true, false} {
			req := httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(strings.Repeat("a", c.size)))
			want := c.want
			if !declared {
				req.ContentLength = -1 // 长度未知: 读到上限才报错, 由处理函数回答
				if want != http.StatusOK {
					want = http.StatusBadRequest
				}
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Errorf("%s %d 字节 (声明长度 %v) 应为 %d, 实际 %d", c.path, c.size, declared, want, rec.Code)
			}
		}
	}
}
