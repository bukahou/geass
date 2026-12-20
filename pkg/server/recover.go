package server

import (
	"errors"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"

	"github.com/bukahou/geass/pkg/rpcerror"
)

// panicResponseMessage 是 panic 时回给调用方的固定文案。
// ⛔ 不带 panic 的内容: 那是 Go 运行时文本 (越界下标、类型名), 内部细节只进 span 与日志。
const panicResponseMessage = "服务内部错误"

// panicErrorWriter 按请求的协议写 Connect 错误 (见 withRecover 的「响应」)。并发安全, 全包共用一个。
var panicErrorWriter = connect.NewErrorWriter()

// withRecover 兜住处理请求时的 panic: 记到服务端 span 上 (exception 事件 + Error), 打一条 ERROR 日志,
// 回调用方一个 internal 错误。
//
// # 为什么要有、为什么放在这里
//
// 不兜的话 panic 由 net/http 接住: 连接被直接断开 (HTTP/2 是重置这个流), 调用方拿不到 5xx,
// span 上也不记异常 —— 只剩 stderr 里一段不带 trace 的栈。所有服务都经 Run 启动, 这一处即覆盖全部服务。
// 它必须在 withTracing 内层才拿得到服务端 span (同 withAccessLog 的说明); 又在 withAccessLog 内层,
// 这次请求照常有一条 5xx 的访问日志。
//
// # 调用栈
//
// 在 defer 里 recover 之后、栈展开之前取, 从出 panic 的那一帧开始 (见 rpcerror.RecordPanic):
// 本中间件、rpcerror 与 runtime.gopanic 的帧都不在栈顶。
//
// # 响应
//
// 用 Connect 的 ErrorWriter 按请求的协议写 internal 错误: Connect 是 HTTP 500 + JSON,
// gRPC 与 gRPC-Web 是 HTTP 200 + grpc-status 13 (协议要求)。其余请求 (网关的 REST) 它按 Connect 的写法
// 回 500 + {"code":"internal","message":...}, 与网关的错误体同形。
// 处理函数已设的头保留 (CORS 等, 否则浏览器连这个 500 都读不到), 只去掉会让错误体解不开的 Content-Length / Content-Encoding。
//
// 响应头已经发出时状态码改不了: 改为中止这次响应 (panic(http.ErrAbortHandler), net/http 断开连接 / 重置流,
// 且不再打一遍栈), 让调用方看到失败, 而不是一个被截断却像是完整的响应。
//
// http.ErrAbortHandler 本身是处理函数主动中止响应的约定 (如 httputil.ReverseProxy), 不是故障: 原样继续 panic, 不记不打。
func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tracked := &responseRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}
			// ⚠️ 必须在这个 defer 里调 (栈还没展开), 见 rpcerror.RecordPanic
			respondToPanic(tracked, r, recovered)
		}()
		next.ServeHTTP(tracked, r)
	})
}

// respondToPanic 记下这次 panic 并回应调用方 (见 withRecover)。
func respondToPanic(w *responseRecorder, r *http.Request, recovered any) {
	ctx := r.Context()
	report := rpcerror.RecordPanic(ctx, recovered)
	slog.ErrorContext(ctx, "处理请求时发生 panic",
		"method", r.Method,
		"path", r.URL.Path,
		"response_started", w.headerWritten,
		string(semconv.ExceptionTypeKey), report.Type,
		string(semconv.ExceptionMessageKey), report.Message,
		string(semconv.ExceptionStacktraceKey), report.Stacktrace,
	)
	if w.headerWritten {
		panic(http.ErrAbortHandler)
	}
	header := w.Header()
	header.Del("Content-Length")
	header.Del("Content-Encoding")
	// 写失败 (调用方已断开) 没有更好的去处, 异常已经记下
	_ = panicErrorWriter.Write(w, r, connect.NewError(connect.CodeInternal, errors.New(panicResponseMessage)))
}
