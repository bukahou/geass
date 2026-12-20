package rpcerror

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/codes"
)

// markerLine 本文件里带 marker 注释的那一行的行号 (出 panic 的行在源码里标出来, 改动行号时测试跟着走)。
func markerLine(t *testing.T, file, marker string) int {
	t.Helper()
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for i, line := range strings.Split(string(src), "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), "// "+marker) {
			if found != 0 {
				t.Fatalf("%s 里 marker %q 出现了不止一次", file, marker)
			}
			found = i + 1
		}
	}
	if found == 0 {
		t.Fatalf("%s 里找不到 marker %q", file, marker)
	}
	return found
}

// 四种常见的 panic: 越界 (运行时经 runtime.goPanicIndex 抛)、空指针 (信号 → runtime.sigpanic)、
// 类型断言 (runtime.panicdottypeE)、显式 panic (直接 runtime.gopanic)。前三种在出错行与 gopanic 之间隔着运行时内部帧。

type linkedNode struct {
	next  *linkedNode
	value int
}

func indexBugInlined(items []int, n int) int {
	return items[n] // PANIC:index-inlined
}

//go:noinline
func indexBug(items []int, n int) int {
	return items[n] // PANIC:index
}

//go:noinline
func nilBug(n *linkedNode) int {
	return n.next.value // PANIC:nil
}

//go:noinline
func assertBug(v any) string {
	return v.(string) // PANIC:assert
}

//go:noinline
func explicitBug() {
	panic(errors.New("显式 panic")) // PANIC:explicit
}

// recordRecovered 模拟恢复中间件: defer 里 recover, 再交给 record (RecordPanic 或对照用的别的取栈方式)。
func recordRecovered(t *testing.T, call func(), record func(recovered any)) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("应当 panic")
		}
		record(recovered)
	}()
	call()
}

// ⭐ 栈顶是出 panic 的那一行: 恢复者 (defer 里的函数)、RecordPanic 自己、runtime.gopanic 与运行时内部帧都不进栈顶;
// 出错函数之后的调用方原样保留。exception 事件三属性齐全, span 标 Error。
func TestRecordPanic_栈顶是出panic的那一行(t *testing.T) {
	for _, c := range []struct {
		name, marker, wantFunc, wantType, wantMsg string
		call                                      func()
	}{
		{"越界 (内联)", "PANIC:index-inlined", "rpcerror.indexBugInlined(", "runtime.boundsError", "index out of range [3] with length 3",
			func() { _ = indexBugInlined([]int{1, 2, 3}, 3) }},
		{"越界", "PANIC:index", "rpcerror.indexBug(", "runtime.boundsError", "index out of range [3] with length 3",
			func() { _ = indexBug([]int{1, 2, 3}, 3) }},
		{"空指针", "PANIC:nil", "rpcerror.nilBug(", "runtime.errorString", "nil pointer dereference",
			func() { _ = nilBug(&linkedNode{}) }},
		{"类型断言", "PANIC:assert", "rpcerror.assertBug(", "*runtime.TypeAssertionError", "interface conversion",
			func() { _ = assertBug(42) }},
		{"显式 panic", "PANIC:explicit", "rpcerror.explicitBug(", "*errors.errorString", "显式 panic",
			func() { explicitBug() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, end := newSpanCtx(t, context.Background())
			var got Panic
			recordRecovered(t, c.call, func(recovered any) { got = RecordPanic(ctx, recovered) })

			fn, loc := topFrame(t, got.Stacktrace)
			wantLoc := "panic_test.go:" + strconv.Itoa(markerLine(t, "panic_test.go", c.marker))
			if !strings.HasPrefix(fn, "github.com/bukahou/geass/pkg/"+c.wantFunc) || !strings.Contains(loc, wantLoc+" ") && !strings.HasSuffix(loc, wantLoc) {
				t.Errorf("栈顶应是 %s 在 %s, 实际 %q %q\n%s", c.wantFunc, wantLoc, fn, loc, got.Stacktrace)
			}
			for _, notOnTop := range []string{"runtime.gopanic(", "rpcerror.RecordPanic(", "rpcerror.recordRecovered.func"} {
				if strings.Contains(got.Stacktrace, notOnTop) {
					t.Errorf("%s 不该进栈:\n%s", notOnTop, got.Stacktrace)
				}
			}
			if !strings.Contains(got.Stacktrace, "TestRecordPanic_栈顶是出panic的那一行") {
				t.Errorf("出错函数之后的调用方应保留:\n%s", got.Stacktrace)
			}

			s := end()
			if s.Status().Code != codes.Error {
				t.Errorf("span 状态 = %v, 期望 Error", s.Status().Code)
			}
			ex := exceptionAttrs(t, s)
			if ex == nil {
				t.Fatal("span 上没有 exception 事件")
			}
			if v := ex["exception.type"].AsString(); v != c.wantType || got.Type != v {
				t.Errorf("exception.type = %q (返回 %q), 期望 %q", v, got.Type, c.wantType)
			}
			if v := ex["exception.message"].AsString(); !strings.Contains(v, c.wantMsg) || got.Message != v {
				t.Errorf("exception.message = %q (返回 %q), 应含 %q", v, got.Message, c.wantMsg)
			}
			if v := ex["exception.stacktrace"].AsString(); v != got.Stacktrace {
				t.Errorf("事件里的栈应与返回的一致:\n%s\n---\n%s", v, got.Stacktrace)
			}
		})
	}
}

// 阳性对照: 同一处用 callStack (Internal 的取栈方式, 只跳过本包) 取栈, 栈顶是恢复者而不是出错行 ——
// 证明上面的断言确实分得出「从出 panic 的那一帧开始」与「从记录的地方开始」。
func TestRecordPanic_对照_按普通错误取栈时栈顶不是出错行(t *testing.T) {
	var stack string
	recordRecovered(t, func() { _ = indexBug([]int{1, 2, 3}, 3) }, func(any) { stack = callStack() })
	fn, _ := topFrame(t, stack)
	if strings.Contains(fn, "rpcerror.indexBug(") {
		t.Fatalf("对照失效: 普通取栈的栈顶也是出错行, 上面的测试分辨不出差别\n%s", stack)
	}
	if !strings.Contains(stack, "runtime.gopanic(") {
		t.Errorf("对照: 普通取栈应看得到 runtime.gopanic (栈还没展开)\n%s", stack)
	}
}

// 不在 panic 中调用 (误用) 时不丢栈: 退回与 Internal 相同的起点 (调用 RecordPanic 的函数)。
func TestRecordPanic_不在panic中调用时栈顶是调用方(t *testing.T) {
	got := RecordPanic(context.Background(), "不是真的 panic")
	fn, _ := topFrame(t, got.Stacktrace)
	if !strings.Contains(fn, "TestRecordPanic_不在panic中调用时栈顶是调用方") {
		t.Errorf("栈顶应是调用方, 实际 %q\n%s", fn, got.Stacktrace)
	}
	if got.Type != "string" || got.Message != "不是真的 panic" {
		t.Errorf("type / message = %q / %q", got.Type, got.Message)
	}
}
