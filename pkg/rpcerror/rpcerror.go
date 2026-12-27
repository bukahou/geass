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
//
// # 调用栈的第一帧
//
// 链路平台把栈里本仓的第一帧当作出错位置, 所以栈从「决定这是内部错误」的处理函数开始:
// 本包自己的帧 (Internal → recordOnSpan → callStack) 不进栈; 各服务的包装 (internalErr 之类)
// 在函数里调一次 Helper, 它的帧也不进栈 —— 与 testing.T.Helper 同一个做法, 按函数认, 不按层数数。
//
// # panic
//
// 请求处理中的 panic 由 pkg/server 的恢复中间件接住, 经 RecordPanic 记成同样的 exception 事件
// (事件的组法与调用栈的写法只在本包一处)。那里的栈从出 panic 的那一帧开始, 见 RecordPanic。
package rpcerror

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
)

// maxMessageRunes 是 exception.message 与 span 状态描述的上限 (按字符计)。
// 驱动报错偶尔会带整段 SQL, 不截的话一条事件能有几 KB。返回给调用方的错误不截。
const maxMessageRunes = 512

// stackBufBytes 是调用栈的长度上限。
//
// SDK 的 RecordError 只留 2048 字节, 一次 Connect 请求的栈 (net/http → 中间件 → connect →
// 处理函数) 常常更长; 处理函数在栈顶, 留 8 KiB 基本能拿到整条栈。超出时从尾部按整帧截断。
const stackBufBytes = 8 << 10

// maxStackFrames 是取栈时最多取的帧数 (一次 Connect 请求的栈约 20–30 帧)。
const maxStackFrames = 64

// helpers 是标记为包装的函数 (runtime.Frame.Function → struct{}), 见 Helper。
var helpers sync.Map

// ownFrames 是本包自己在取栈路径上的函数; 取栈时与 helpers 一样从栈顶跳过。
// 按函数值取名字 (不手写字符串), 改名或挪包时跟着变。在 init 里填: 这几个函数间接引用它, 写成变量初始化会成环。
var ownFrames map[string]bool

func init() {
	ownFrames = funcNames(Internal, InternalMasked, UnavailableMasked, recordOnSpan, callStack, currentFrames, RecordPanic, panicStack)
}

func funcNames(fns ...any) map[string]bool {
	out := make(map[string]bool, len(fns))
	for _, fn := range fns {
		out[runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()] = true
	}
	return out
}

// Helper 把调用它的函数标记为包装 (各服务的 internalErr 之类): 记调用栈时跳过它的帧,
// 栈从调用这个包装的处理函数开始。在包装函数里、调 Internal / InternalMasked 之前调一次。
func Helper() {
	var pc [1]uintptr
	if runtime.Callers(2, pc[:]) == 0 {
		return
	}
	frame, _ := runtime.CallersFrames(pc[:]).Next()
	helpers.Store(frame.Function, struct{}{})
}

// skippedAtTop 这一帧是本包或包装: 出现在栈顶时跳过。
func skippedAtTop(function string) bool {
	if ownFrames[function] {
		return true
	}
	_, ok := helpers.Load(function)
	return ok
}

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

// UnavailableMasked 与 InternalMasked 相同, 但其余的错误给 CodeUnavailable (503): 用于「现在查不了, 稍后再试」的故障 ——
// 客户端据此保留原来的状态, 不会当成一个确定的结果。
func UnavailableMasked(ctx context.Context, err error, public string) error {
	if err == nil {
		err = errNilCause
	}
	code := recordOnSpan(ctx, err)
	if code == connect.CodeInternal {
		code = connect.CodeUnavailable
	}
	return connect.NewError(code, errors.New(public))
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
	recordException(span, errorType(err), err.Error(), callStack())
	return code
}

// errorType 是 exception.type 的取法: semconv 的错误类型推导, 去掉 fmt.Errorf 的包装后的具体类型
// (如 *mysql.MySQLError、*connect.Error), 与 error.type 的取法一致。
func errorType(err error) string {
	return semconv.ErrorType(err).Value.AsString()
}

// recordException 在 span 上记一个 exception 事件 (type / message / stacktrace 三个 semconv 属性) 并标 Error。
// message 截到 maxMessageRunes, 状态描述用截过的同一句。
//
// ⚠️ 不用 span.RecordError: 它把 exception.message 原样追加在我们给的属性之后
// (截不了), 调用栈也只留 2048 字节。这里按同样的事件名与 semconv 属性自己组。
func recordException(span trace.Span, excType, message, stack string) {
	msg := truncateRunes(message, maxMessageRunes)
	span.AddEvent(semconv.ExceptionEventName, trace.WithAttributes(
		semconv.ExceptionType(excType),
		semconv.ExceptionMessage(msg),
		semconv.ExceptionStacktrace(stack),
	))
	span.SetStatus(codes.Error, msg)
}

// callStack 取当前 goroutine 的调用栈: 栈顶连续的本包帧与包装帧跳过 (见包注释); 之后的帧原样保留。
func callStack() string {
	frames := currentFrames()
	return formatStack(frames[firstOutsideOwn(frames):])
}

// firstOutsideOwn 栈顶第一个既不是本包、也不是包装 (见 Helper) 的帧的下标。
func firstOutsideOwn(frames []runtime.Frame) int {
	start := 0
	for start < len(frames) && skippedAtTop(frames[start].Function) {
		start++
	}
	return start
}

// currentFrames 取当前 goroutine 的调用栈帧 (内联的帧已展开), 到 runtime.goexit 之前为止。
// 栈顶是本函数与调用它的本包函数, 由调用方决定从哪一帧开始。
func currentFrames() []runtime.Frame {
	pcs := make([]uintptr, maxStackFrames)
	iter := runtime.CallersFrames(pcs[:runtime.Callers(1, pcs)])
	frames := make([]runtime.Frame, 0, maxStackFrames)
	for {
		f, more := iter.Next()
		if f.Function == "runtime.goexit" {
			break
		}
		frames = append(frames, f)
		if !more {
			break
		}
	}
	return frames
}

// formatStack 把帧写成 Go 运行时 (panic 输出) 的格式: goroutine 行, 每帧「函数(...)」与
// 「\t文件:行 +0x偏移」两行 (内联的帧没有偏移)。超出 stackBufBytes 时从尾部按整帧截断。
// ⚠️ 实参不写出来 (一律 "(...)", 运行时对内联帧也这么写): 实参是寄存器与指针的原始值, 对定位没有用。
func formatStack(frames []runtime.Frame) string {
	var b strings.Builder
	b.WriteString(goroutineLine())
	for _, f := range frames {
		entry := fmt.Sprintf("%s(...)\n\t%s:%d", f.Function, f.File, f.Line)
		if f.Func != nil && f.Entry != 0 {
			entry += fmt.Sprintf(" +0x%x", f.PC-f.Entry)
		}
		if b.Len()+len(entry)+1 > stackBufBytes {
			break
		}
		b.WriteString(entry)
		b.WriteByte('\n')
	}
	return b.String()
}

// goroutineLine 运行时栈的第一行 (「goroutine N [running]:」), 取自 runtime.Stack 的开头。
func goroutineLine() string {
	buf := make([]byte, 64)
	head := string(buf[:runtime.Stack(buf, false)])
	if i := strings.IndexByte(head, '\n'); i >= 0 {
		return head[:i+1]
	}
	return "goroutine [running]:\n"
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
