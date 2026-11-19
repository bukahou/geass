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
	h := NewRequestLimits(10, time.Second)(next)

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
