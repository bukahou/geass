package server

import (
	"bufio"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// headerUserID 是 gateway 验签后注入的用户标识 header。
//
// ⚠️ 这个常量在 internal/gateway/middleware 里也有一份 (MetadataKeyUserID)。
// 重复是必要的: pkg/ 不能 import internal/ (Go 编译期禁止, 也违反本仓分层),
// 而访问日志又确实需要它。改动时两处必须同步。
const headerUserID = "X-User-Id"

// withAccessLog 记录每个请求一条访问日志。
//
// # 为什么有了 trace 还要访问日志
//
// span 回答"请求走了哪些服务、每跳多久", 访问日志回答"这一次具体是谁、
// 打了什么、结果如何"。两者互补: 排障时先用日志按 status/user_id 筛出问题
// 请求, 再拿它的 trace_id 跳进链路看细节。
//
// trace_id 不必手写 —— 本中间件包在 withTracing 【外层】, 此时 ctx 里已有 span,
// otelslog 会自动把 TraceId / SpanId 填进日志记录。
//
// # 级别策略
//
//	5xx → ERROR  服务端故障, 需要人介入
//	4xx → INFO   客户端问题 (含 Connect 的 not_found → 404), 是正常业务流程
//	其余 → INFO
//
// 4xx 刻意【不记 WARN】: geass 是媒体站, "查不到某个资源"是高频正常事件,
// 记成 WARN 会让告警噪声淹没真正值得看的东西。ERROR/WARN 应该少到每条都值得看。
func withAccessLog(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !shouldObserve(r) {
			handler.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		recorder := &responseRecorder{ResponseWriter: w, status: http.StatusOK}
		handler.ServeHTTP(recorder, r)

		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"bytes", recorder.written,
		}
		// 只在验签通过时才有值; 公开端点与未登录请求不带这个字段
		if userID := r.Header.Get(headerUserID); userID != "" {
			attrs = append(attrs, "user_id", userID)
		}

		slog.Log(r.Context(), levelForStatus(recorder.status), "请求完成", attrs...)
	})
}

// levelForStatus 把 HTTP 状态码映射成日志级别。
func levelForStatus(status int) slog.Level {
	if status >= http.StatusInternalServerError {
		return slog.LevelError
	}
	return slog.LevelInfo
}

// ============ ResponseWriter 包装 ============

// responseRecorder 包装 http.ResponseWriter 以捕获状态码与响应字节数。
//
// # 为什么必须透传可选接口
//
// http.ResponseWriter 只是最小接口, 真实实现还带 Flusher / Hijacker /
// ReaderFrom。一旦被朴素地包一层, 这些能力就断了 —— 表现为流式响应不刷新、
// 连接接管失败、sendfile 优化失效。本仓 4 个 driver 全部启用了 h2c
// (SetUnencryptedHTTP2), Connect 的多协议支持依赖 HTTP/2, 所以这不是理论风险。
//
// 两条兜底都做:
//   - Unwrap(): Go 1.20+ 的 http.ResponseController 靠它找到底层实现
//   - 显式实现三个接口: 兼容仍在做直接类型断言的旧代码
type responseRecorder struct {
	http.ResponseWriter
	status  int
	written int64
}

func (w *responseRecorder) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseRecorder) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.written += int64(n)
	return n, err
}

// Unwrap 让 http.ResponseController 能拿到底层 ResponseWriter。
func (w *responseRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush 透传流式刷新 (SSE / 流式 RPC 依赖)。
func (w *responseRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack 透传连接接管 (WebSocket 等依赖)。
func (w *responseRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, errors.New("server: 底层 ResponseWriter 不支持 Hijack")
}

// ReadFrom 透传 sendfile 快路径; 底层不支持时退回逐块拷贝。
//
// 注意这里不能直接 io.Copy(w.ResponseWriter, src) —— 那样会绕过本包装的
// Write, 导致 written 计数丢失。退化路径用 io.Copy(w, src) 走自己的 Write。
func (w *responseRecorder) ReadFrom(src io.Reader) (int64, error) {
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		n, err := rf.ReadFrom(src)
		w.written += n
		return n, err
	}
	return io.Copy(struct{ io.Writer }{w}, src)
}

// 编译期断言: 保证包装器实现了所有需要透传的接口。
// 少一个都会在这里报错, 而不是等到生产上某个流式接口莫名不工作。
var (
	_ http.ResponseWriter = (*responseRecorder)(nil)
	_ http.Flusher        = (*responseRecorder)(nil)
	_ http.Hijacker       = (*responseRecorder)(nil)
	_ io.ReaderFrom       = (*responseRecorder)(nil)
)
