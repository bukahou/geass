package rpcerror

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
)

// dbError 模拟驱动返回的带类型错误 (值类型, 便于断言 exception.type 的写法)。
type dbError struct{ msg string }

func (e dbError) Error() string { return e.msg }

// newSpanCtx 开一个录制中的 span, 返回带它的 ctx 与内存导出器。
func newSpanCtx(t *testing.T, parent context.Context) (context.Context, func() sdktrace.ReadOnlySpan) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	ctx, span := tp.Tracer("test").Start(parent, "handler")
	return ctx, func() sdktrace.ReadOnlySpan {
		span.End()
		ended := rec.Ended()
		if len(ended) != 1 {
			t.Fatalf("应有 1 个结束的 span, 实际 %d", len(ended))
		}
		return ended[0]
	}
}

// exceptionAttrs 取 span 上唯一一个 exception 事件的属性 (没有返回 nil)。
func exceptionAttrs(t *testing.T, s sdktrace.ReadOnlySpan) map[attribute.Key]attribute.Value {
	t.Helper()
	var found map[attribute.Key]attribute.Value
	for _, ev := range s.Events() {
		if ev.Name != "exception" {
			continue
		}
		if found != nil {
			t.Fatal("同一次错误记了多个 exception 事件")
		}
		found = map[attribute.Key]attribute.Value{}
		for _, kv := range ev.Attributes {
			if _, dup := found[kv.Key]; dup {
				t.Errorf("exception 事件里 %s 出现了两次", kv.Key)
			}
			found[kv.Key] = kv.Value
		}
	}
	return found
}

// fakeAPI 模拟一个处理函数: 调用栈里要能看到它的名字。
type fakeAPI struct{}

func (fakeAPI) BatchCheck(ctx context.Context, cause error) error {
	return Internal(ctx, cause)
}

// ⭐ 真错误: 返回 Internal, 当前 span 标 Error, 记一个三属性齐全的 exception 事件,
// 栈里有具体的处理函数 —— 这是「定位到代码」的核心。
func TestInternal_真错误记异常与调用栈(t *testing.T) {
	ctx, end := newSpanCtx(t, context.Background())
	cause := fmt.Errorf("查询收藏失败: %w", dbError{msg: "Table 'geass.favorites' doesn't exist"})

	err := fakeAPI{}.BatchCheck(ctx, cause)

	if got := connect.CodeOf(err); got != connect.CodeInternal {
		t.Fatalf("code = %v, 期望 internal", got)
	}
	if !errors.Is(err, cause) {
		t.Error("返回的错误应包住原错误 (调用方仍能 errors.Is)")
	}
	s := end()
	if s.Status().Code != codes.Error {
		t.Errorf("span 状态 = %v, 期望 Error", s.Status().Code)
	}
	ex := exceptionAttrs(t, s)
	if ex == nil {
		t.Fatal("没有 exception 事件")
	}
	if got := ex["exception.type"].AsString(); got != "github.com/bukahou/geass/pkg/rpcerror.dbError" {
		t.Errorf("exception.type = %q, 期望去掉 fmt.Errorf 包装后的驱动错误类型", got)
	}
	if got := ex["exception.message"].AsString(); got != cause.Error() {
		t.Errorf("exception.message = %q, 期望 %q", got, cause.Error())
	}
	stack := ex["exception.stacktrace"].AsString()
	if !strings.Contains(stack, "rpcerror.fakeAPI.BatchCheck") {
		t.Errorf("调用栈里没有处理函数 BatchCheck:\n%s", stack)
	}
	if !strings.Contains(stack, "rpcerror_test.go:") {
		t.Errorf("调用栈里没有处理函数所在的 文件:行:\n%s", stack)
	}
}

// ⭐ 请求已取消 (客户端断开): 返回 Canceled (Connect 协议 HTTP 499), span 不标 Error、不记异常。
// 判断看请求 ctx, 不看 err —— 驱动这时返回的是「连接已关闭」, errors.Is(err, context.Canceled) 判不出。
func TestInternal_请求取消不算错误(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	ctx, end := newSpanCtx(t, parent)
	cancel()

	err := Internal(ctx, errors.New("invalid connection: use of closed network connection"))

	if got := connect.CodeOf(err); got != connect.CodeCanceled {
		t.Fatalf("code = %v, 期望 canceled", got)
	}
	s := end()
	if s.Status().Code == codes.Error {
		t.Error("客户端取消不该把 span 标成 Error")
	}
	if ex := exceptionAttrs(t, s); ex != nil {
		t.Errorf("客户端取消不该记 exception, 实际: %v", ex)
	}
}

// 请求没取消、只是错误链里有 context.Canceled (如内部子任务被兄弟任务取消): 仍是内部错误。
func TestInternal_错误链里的Canceled不算客户端取消(t *testing.T) {
	ctx, end := newSpanCtx(t, context.Background())

	err := Internal(ctx, fmt.Errorf("并发查询被取消: %w", context.Canceled))

	if got := connect.CodeOf(err); got != connect.CodeInternal {
		t.Fatalf("code = %v, 期望 internal (请求本身没取消)", got)
	}
	if end().Status().Code != codes.Error {
		t.Error("应标 Error")
	}
}

// ⭐ 超时: 返回 DeadlineExceeded (HTTP 504), 仍记异常、标 Error —— 超时是要看的问题, 只是与缺陷分开。
func TestInternal_超时返回DeadlineExceeded(t *testing.T) {
	t.Run("请求ctx已超时", func(t *testing.T) {
		parent, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		ctx, end := newSpanCtx(t, parent)

		err := Internal(ctx, errors.New("i/o timeout"))

		if got := connect.CodeOf(err); got != connect.CodeDeadlineExceeded {
			t.Fatalf("code = %v, 期望 deadline_exceeded", got)
		}
		s := end()
		if s.Status().Code != codes.Error {
			t.Error("超时应标 Error")
		}
		if exceptionAttrs(t, s) == nil {
			t.Error("超时应记 exception")
		}
	})
	t.Run("错误链里有DeadlineExceeded", func(t *testing.T) {
		ctx, end := newSpanCtx(t, context.Background())

		err := Internal(ctx, fmt.Errorf("调下游超时: %w", context.DeadlineExceeded))

		if got := connect.CodeOf(err); got != connect.CodeDeadlineExceeded {
			t.Fatalf("code = %v, 期望 deadline_exceeded", got)
		}
		if end().Status().Code != codes.Error {
			t.Error("超时应标 Error")
		}
	})
}

// 异常消息截到 512 字 (按字符, 不切坏 UTF-8)。返回给调用方的错误不截。
func TestInternal_异常消息截断(t *testing.T) {
	ctx, end := newSpanCtx(t, context.Background())
	long := strings.Repeat("数据库", 400) // 1200 字

	err := Internal(ctx, errors.New(long))

	ex := exceptionAttrs(t, end())
	if ex == nil {
		t.Fatal("没有 exception 事件")
	}
	msg := ex["exception.message"].AsString()
	if n := utf8.RuneCountInString(msg); n != maxMessageRunes {
		t.Errorf("exception.message 有 %d 字, 期望截到 %d", n, maxMessageRunes)
	}
	if !utf8.ValidString(msg) {
		t.Error("截断切坏了 UTF-8")
	}
	if !strings.HasPrefix(long, strings.TrimSuffix(msg, "…")) {
		t.Error("截断后应是原文的前缀")
	}
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Message() != long {
		t.Error("返回给调用方的错误不该被截断")
	}
}

// InternalMasked: 调用方只看到固定文案, span 上记的是真实错误。
func TestInternalMasked(t *testing.T) {
	ctx, end := newSpanCtx(t, context.Background())

	err := InternalMasked(ctx, errors.New("Error 1146: Table 'geass.collections' doesn't exist"), "library 服务内部错误")

	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInternal || ce.Message() != "library 服务内部错误" {
		t.Fatalf("返回 = %v, 期望 internal + 固定文案", err)
	}
	if got := exceptionAttrs(t, end())["exception.message"].AsString(); !strings.Contains(got, "1146") {
		t.Errorf("span 上应记真实错误, 实际 %q", got)
	}
}

// 没有 span (OTel 未启用) 时照常返回, 不 panic。
func TestInternal_没有span(t *testing.T) {
	if got := connect.CodeOf(Internal(context.Background(), errors.New("x"))); got != connect.CodeInternal {
		t.Errorf("code = %v", got)
	}
}

// ============ 端到端: 真实的 Connect 处理链 + otelhttp ============

// favoriteStub 只实现 BatchCheck, 行为由 cause 决定。
type favoriteStub struct {
	favoritev1connect.UnimplementedFavoriteServiceHandler
	started chan struct{} // 非 nil 时: 通知已进入处理函数, 再等客户端断开
}

func (f *favoriteStub) BatchCheck(ctx context.Context, _ *connect.Request[favoritev1.BatchCheckRequest]) (*connect.Response[favoritev1.BatchCheckResponse], error) {
	if f.started != nil {
		close(f.started)
		<-ctx.Done()
		return nil, Internal(ctx, errors.New("invalid connection: use of closed network connection"))
	}
	return nil, Internal(ctx, dbError{msg: "Table 'geass.favorites' doesn't exist"})
}

// startStub 起一个与生产同形的服务端: otelhttp 包在 Connect handler 外 (见 pkg/server)。
func startStub(t *testing.T, stub *favoriteStub) (*httptest.Server, *tracetest.SpanRecorder) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	path, h := favoritev1connect.NewFavoriteServiceHandler(stub)
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewServer(otelhttp.NewHandler(mux, "server", otelhttp.WithTracerProvider(tp)))
	t.Cleanup(srv.Close)
	return srv, rec
}

// waitServerSpan 等服务端 span 结束 (客户端返回时服务端可能还没收尾)。
func waitServerSpan(t *testing.T, rec *tracetest.SpanRecorder) sdktrace.ReadOnlySpan {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ended := rec.Ended(); len(ended) > 0 {
			return ended[0]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("服务端 span 没有结束")
	return nil
}

func statusCodeAttr(s sdktrace.ReadOnlySpan) int64 {
	for _, kv := range s.Attributes() {
		if kv.Key == "http.response.status_code" {
			return kv.Value.AsInt64()
		}
	}
	return 0
}

// ⭐ 客户端中途断开: 服务端 span 记 499、不是 Error。
// 服务间走的是 Connect 协议 (各 client 都没开 WithGRPC), canceled 才会落成 HTTP 499 ——
// 若换成 gRPC 协议, HTTP 状态永远是 200, 本测试会失败。
func TestEndToEnd_客户端取消记499且不标Error(t *testing.T) {
	stub := &favoriteStub{started: make(chan struct{})}
	srv, rec := startStub(t, stub)
	client := favoritev1connect.NewFavoriteServiceClient(srv.Client(), srv.URL)

	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-stub.started; cancel() }()
	_, _ = client.BatchCheck(ctx, connect.NewRequest(&favoritev1.BatchCheckRequest{}))

	s := waitServerSpan(t, rec)
	if got := statusCodeAttr(s); got != 499 {
		t.Errorf("http.response.status_code = %d, 期望 499", got)
	}
	if s.Status().Code == codes.Error {
		t.Error("客户端取消不该把服务端 span 标成 Error")
	}
	if ex := exceptionAttrs(t, s); ex != nil {
		t.Errorf("客户端取消不该记 exception: %v", ex)
	}
}

// ⭐ 真错误: 服务端 span 是 500 + Error, exception 事件的栈里有处理函数。
func TestEndToEnd_真错误的栈里有处理函数(t *testing.T) {
	srv, rec := startStub(t, &favoriteStub{})
	client := favoritev1connect.NewFavoriteServiceClient(srv.Client(), srv.URL)

	_, err := client.BatchCheck(context.Background(), connect.NewRequest(&favoritev1.BatchCheckRequest{}))
	if got := connect.CodeOf(err); got != connect.CodeInternal {
		t.Fatalf("客户端拿到 %v, 期望 internal", got)
	}

	s := waitServerSpan(t, rec)
	if got := statusCodeAttr(s); got != 500 {
		t.Errorf("http.response.status_code = %d, 期望 500", got)
	}
	if s.Status().Code != codes.Error {
		t.Error("应标 Error")
	}
	ex := exceptionAttrs(t, s)
	if ex == nil {
		t.Fatal("没有 exception 事件")
	}
	stack := ex["exception.stacktrace"].AsString()
	if fn, _ := topFrame(t, stack); !strings.HasPrefix(fn, "github.com/bukahou/geass/pkg/rpcerror.(*favoriteStub).BatchCheck(") {
		t.Errorf("栈顶应是处理函数 (*favoriteStub).BatchCheck, 实际 %q:\n%s", fn, stack)
	}
	t.Logf("栈长度 %d 字节:\n%s", len(stack), stack)
}
