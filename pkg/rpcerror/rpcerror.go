// Package rpcerror 把处理函数里的内部错误转成返回给调用方的 Connect 错误,
// 同时把它记到当前 span 上 —— 让一次 500 能在链路里定位到处理函数与行号。
//
// # 为什么在这里记, 而不是在外层中间件
//
// 调用栈只有在离出错最近、还拿得到它的地方才有用: 中间件里取栈, 只会得到中间件自己。
// 各服务的 internalErr 正好是「处理函数决定这是内部错误」的那一行, 所以收口到这里。
//
// # 三种结果
//
//	请求已取消 (客户端断开)  → CodeCanceled (Connect 协议 HTTP 499), span 不标 Error、不记异常
//	超时                     → CodeDeadlineExceeded (504), 记异常、标 Error
//	其余                     → CodeInternal (500), 记异常、标 Error
//
// 取消与否看【请求 ctx】, 不看 err: 客户端断开时驱动报的是「连接已关闭」之类,
// errors.Is(err, context.Canceled) 判不出来。反过来, 错误链里有 context.Canceled
// 而请求本身没取消 (如并发子任务被兄弟任务取消), 仍是内部错误。
package rpcerror

import (
	"context"
	"errors"
	"runtime"
	"unicode/utf8"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
)

// maxMessageRunes 是 exception.message 与 span 状态描述的上限 (按字符计)。
// 驱动报错偶尔会带整段 SQL, 不截的话一条事件能有几 KB。返回给调用方的错误不截。
const maxMessageRunes = 512

// stackBufBytes 是调用栈的缓冲上限。
//
// SDK 的 RecordError 只留 2048 字节, 一次 Connect 请求的栈 (net/http → 中间件 → connect →
// 处理函数) 常常更长; 处理函数在栈顶附近, 留 8 KiB 基本能拿到整条栈。超出时从尾部截断。
const stackBufBytes = 8 << 10

// errNilCause 兜底调用方误传 nil 的情形 (否则 err.Error() 会 panic)。
var errNilCause = errors.New("内部错误 (调用方未提供原因)")

// Internal 记下 err 并返回给调用方的 Connect 错误, 错误文本透出原文 (见包注释的三种结果)。
func Internal(ctx context.Context, err error) error {
	if err == nil {
		err = errNilCause
	}
	return connect.NewError(recordOnSpan(ctx, err), err)
}

// InternalMasked 与 Internal 相同, 但返回给调用方的只有 public 这句固定文案 ——
// 用于不想把驱动报错 (可能带表名与 SQL 片段) 透给调用方的服务。真实错误仍记在 span 上。
func InternalMasked(ctx context.Context, err error, public string) error {
	if err == nil {
		err = errNilCause
	}
	return connect.NewError(recordOnSpan(ctx, err), errors.New(public))
}

// recordOnSpan 按请求状态定错误码; 需要时把异常记到 ctx 里的当前 span 上。
func recordOnSpan(ctx context.Context, err error) connect.Code {
	ctxErr := ctx.Err()
	if errors.Is(ctxErr, context.Canceled) {
		return connect.CodeCanceled
	}
	code := connect.CodeInternal
	if errors.Is(ctxErr, context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		code = connect.CodeDeadlineExceeded
	}

	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() {
		return code
	}
	msg := truncateRunes(err.Error(), maxMessageRunes)
	// ⚠️ 不用 span.RecordError: 它把 exception.message 原样追加在我们给的属性之后
	// (截不了), 调用栈也只留 2048 字节。这里按同样的事件名与 semconv 属性自己组。
	span.AddEvent(semconv.ExceptionEventName, trace.WithAttributes(
		// exception.type 取 semconv 的错误类型推导: 去掉 fmt.Errorf 的包装后的具体类型
		// (如 *mysql.MySQLError、*connect.Error), 与 error.type 的取法一致。
		semconv.ExceptionType(semconv.ErrorType(err).Value.AsString()),
		semconv.ExceptionMessage(msg),
		semconv.ExceptionStacktrace(callStack()),
	))
	span.SetStatus(codes.Error, msg)
	return code
}

// callStack 取当前 goroutine 的调用栈, Go 运行时的原生格式 (与 panic 输出相同)。
func callStack() string {
	buf := make([]byte, stackBufBytes)
	return string(buf[:runtime.Stack(buf, false)])
}

// truncateRunes 把 s 截到最多 limit 个字符, 截过的以「…」结尾; 不切坏 UTF-8。
func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	n := 0
	for i := range s {
		if n == limit-1 {
			return s[:i] + "…"
		}
		n++
	}
	return s
}
