package rpcerror

import (
	"context"
	"fmt"
	"reflect"
	"runtime"

	"go.opentelemetry.io/otel/trace"
)

// Panic 是一次 panic 记下的异常信息, 与 span 上 exception 事件的三个属性同值 (Message 已截过)。
// 调用方写日志时用它, 日志与链路里的同一次异常一字不差。
type Panic struct {
	Type       string
	Message    string
	Stacktrace string
}

// RecordPanic 把 recover() 拿到的值作为异常记到 ctx 的当前 span 上 (exception 事件 + 状态 Error, 写法同 Internal),
// 返回记下的信息。span 不在记录时只返回信息 (调用方仍要写日志)。
//
// ⚠️ 必须在 defer 的函数里、recover() 之后、这个函数返回之前调用: 那时栈还没展开, 出 panic 的那一帧还在栈上;
// 换到别处 (如另起 goroutine、或把值传出 defer 再记) 取到的就只是调用方自己。
//
// 栈从出 panic 的那一帧开始: runtime.gopanic 以上的帧 (恢复中间件、本包) 与紧接其下的运行时内部帧
// (越界的 runtime.goPanicIndex、空指针的 runtime.sigpanic 之类) 都不进栈, 与 Go 运行时打印 panic 时隐藏的帧一致;
// 之后的帧原样保留。
func RecordPanic(ctx context.Context, recovered any) Panic {
	p := Panic{
		Type:       panicType(recovered),
		Message:    truncateRunes(fmt.Sprint(recovered), maxMessageRunes),
		Stacktrace: panicStack(),
	}
	if span := trace.SpanFromContext(ctx); span.IsRecording() {
		recordException(span, p.Type, p.Message, p.Stacktrace)
	}
	return p
}

// panicType 是 exception.type: 值是 error 时与 Internal 同一取法 (运行时错误如 runtime.boundsError),
// 其余取值的类型名 (panic("…") 是 string)。
func panicType(recovered any) string {
	if err, ok := recovered.(error); ok {
		return errorType(err)
	}
	if t := reflect.TypeOf(recovered); t != nil {
		return t.String()
	}
	return "<nil>"
}

// panicStack 当前 goroutine 的调用栈, 从出 panic 的那一帧开始 (见 RecordPanic)。
func panicStack() string {
	frames := currentFrames()
	return formatStack(frames[panicOrigin(frames):])
}

// panicOrigin 出 panic 的那一帧的下标: 离栈顶最近的 runtime.gopanic (即 recover() 拿到的那次 panic) 之下,
// 跳过运行时的内部帧。栈上没有 runtime.gopanic (不是在 panic 中调用的) 时退回 callStack 的起点。
func panicOrigin(frames []runtime.Frame) int {
	for i, f := range frames {
		if f.Function != "runtime.gopanic" {
			continue
		}
		i++
		for i < len(frames) && isRuntimeInternal(frames[i].Function) {
			i++
		}
		return i
	}
	return firstOutsideOwn(frames)
}

// isRuntimeInternal runtime 包的未导出函数 (含方法): Go 运行时的 traceback 默认隐藏的那一类。
func isRuntimeInternal(function string) bool {
	const prefix = "runtime."
	if len(function) <= len(prefix) || function[:len(prefix)] != prefix {
		return false
	}
	first := function[len(prefix)]
	return first < 'A' || first > 'Z'
}
