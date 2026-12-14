package rpcerror

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// topFrame 取 exception.stacktrace 的第一帧: 函数行与「文件:行」行 (跳过开头的 goroutine 行)。
func topFrame(t *testing.T, stack string) (fn, loc string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(stack), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "goroutine ") {
		t.Fatalf("栈的格式不对 (应是 goroutine 行 + 每帧两行):\n%s", stack)
	}
	return lines[1], strings.TrimSpace(lines[2])
}

// ⭐ 栈顶是调用 Internal 的处理函数: rpcerror 自己的帧 (Internal → recordOnSpan → callStack) 不进栈。
// 链路平台按「本仓的第一帧」显示出错位置; 栈顶若是 rpcerror, 每个 500 都会显示成 rpcerror.go。
func TestInternal_栈顶是处理函数(t *testing.T) {
	ctx, end := newSpanCtx(t, context.Background())
	_ = fakeAPI{}.BatchCheck(ctx, errors.New("真错误"))
	stack := exceptionAttrs(t, end())["exception.stacktrace"].AsString()

	fn, loc := topFrame(t, stack)
	if !strings.HasPrefix(fn, "github.com/bukahou/geass/pkg/rpcerror.fakeAPI.BatchCheck(") {
		t.Errorf("栈顶应是处理函数 fakeAPI.BatchCheck, 实际 %q\n%s", fn, stack)
	}
	if !strings.Contains(loc, "rpcerror_test.go:") {
		t.Errorf("栈顶的位置应在处理函数所在的文件, 实际 %q", loc)
	}
	for _, own := range []string{"rpcerror.Internal(", "rpcerror.recordOnSpan(", "rpcerror.callStack("} {
		if strings.Contains(stack, own) {
			t.Errorf("rpcerror 自己的帧 %s 不该进栈:\n%s", own, stack)
		}
	}
}

// 各服务的包装 (internalErr) 的两种样子: 编译器内联的 (实际的 internalErr 都很短) 与不内联的。
func inlinedInternalErr(ctx context.Context, err error) error {
	Helper()
	return Internal(ctx, err)
}

//go:noinline
func outlinedInternalErr(ctx context.Context, err error) error {
	Helper()
	return Internal(ctx, err)
}

type songsAPI struct{}

func (songsAPI) ListSongs(ctx context.Context) error {
	return inlinedInternalErr(ctx, errors.New("真错误"))
}

func (songsAPI) ListAlbums(ctx context.Context) error {
	return outlinedInternalErr(ctx, errors.New("真错误"))
}

// ⭐ 经包装调用: 栈顶是调用包装的处理函数, 包装 (调过 Helper) 与 rpcerror 自己的帧都不进栈;
// 处理函数之后的帧 (调用方) 原样保留。阳性对照: 没调 Helper 的包装照常进栈。
func TestInternal_经包装调用时栈顶是处理函数(t *testing.T) {
	for _, c := range []struct {
		name, wantTop, wrapper string
		call                   func(context.Context) error
	}{
		{"内联的包装", "rpcerror.songsAPI.ListSongs(", "rpcerror.inlinedInternalErr(", songsAPI{}.ListSongs},
		{"不内联的包装", "rpcerror.songsAPI.ListAlbums(", "rpcerror.outlinedInternalErr(", songsAPI{}.ListAlbums},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, end := newSpanCtx(t, context.Background())
			_ = c.call(ctx)
			stack := exceptionAttrs(t, end())["exception.stacktrace"].AsString()
			fn, loc := topFrame(t, stack)
			if !strings.HasPrefix(fn, "github.com/bukahou/geass/pkg/"+c.wantTop) || !strings.Contains(loc, "stack_test.go:") {
				t.Errorf("栈顶应是 %s (stack_test.go), 实际 %q %q\n%s", c.wantTop, fn, loc, stack)
			}
			if strings.Contains(stack, c.wrapper) {
				t.Errorf("包装 %s 不该进栈:\n%s", c.wrapper, stack)
			}
			if !strings.Contains(stack, "TestInternal_经包装调用时栈顶是处理函数") {
				t.Errorf("处理函数之后的调用方应保留:\n%s", stack)
			}
		})
	}

	ctx, end := newSpanCtx(t, context.Background())
	_ = notMarkedWrapper(ctx, errors.New("真错误"))
	if fn, _ := topFrame(t, exceptionAttrs(t, end())["exception.stacktrace"].AsString()); !strings.Contains(fn, "rpcerror.notMarkedWrapper(") {
		t.Errorf("对照: 没调 Helper 的包装应留在栈顶, 实际 %q", fn)
	}
}

//go:noinline
func notMarkedWrapper(ctx context.Context, err error) error {
	return Internal(ctx, err)
}
