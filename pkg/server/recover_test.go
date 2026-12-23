package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	grpccodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// ============ 被测的「真实疏忽」: 处理函数 → 辅助函数 → 出错的那一行 ============

// servePagedTitle 按页码 (从 1 开始) 回一个标题。
func servePagedTitle(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	_, _ = io.WriteString(w, titleOnPage([]string{"甲", "乙", "丙"}, page))
}

// titleOnPage 少减了 1: 最后一页越界。
func titleOnPage(titles []string, page int) string {
	return titles[page] // PANIC:title-on-page
}

const panicProcedure = "/geass.test.v1.PanicService/Boom"

// panicRPC 同一个疏忽经 Connect 处理函数触发 (三种协议共用这一个处理函数)。
func panicRPC(_ context.Context, _ *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
	return connect.NewResponse(&emptypb.Empty{}), errors.New(titleOnPage([]string{"甲", "乙", "丙"}, 3))
}

// ============ 测试装置 ============

// withoutRecover 是对照用的链: 与 buildHandlerChain 相同, 只少了 withRecover。
func withoutRecover(handler http.Handler, routeNames bool) http.Handler {
	return withHealth(withTracing(withAccessLog(handler), routeNames))
}

// installSpanRecorder 把全局 TracerProvider 换成写内存的 (otelhttp 每个请求现取全局的), 测完换回。
func installSpanRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	previous := otel.GetTracerProvider()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = provider.Shutdown(context.Background())
	})
	return recorder
}

// lockedBuffer 是并发安全的日志缓冲 (日志在服务端 goroutine 里写)。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) entries(t *testing.T) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(b.buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("日志不是合法 JSON: %v, 内容: %q", err, line)
		}
		out = append(out, m)
	}
	return out
}

func captureLogsConcurrent(t *testing.T) *lockedBuffer {
	t.Helper()
	buf := &lockedBuffer{}
	restore := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(restore) })
	return buf
}

// startServer 起一个同时收 HTTP/1.1 与 h2c 的服务端 (与 pkg/server/nethttp 相同的协议配置)。
// net/http 自己接住 panic 时打的栈丢掉 (对照组会触发)。
func startServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(handler)
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	srv.Config.Protocols = protocols
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

// h2cClient 只说 h2c 的客户端 (gRPC 要 HTTP/2; 与服务间调用的 otelx.NewHTTPClient 同一协议)。
func h2cClient() *http.Client {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	return &http.Client{Transport: &http.Transport{Protocols: protocols}, Timeout: 5 * time.Second}
}

// endedServerSpan 等服务端 span 结束 (响应可能先于 span.End 到达调用方), 最多 2 秒。
func endedServerSpan(t *testing.T, recorder *tracetest.SpanRecorder) sdktrace.ReadOnlySpan {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		for _, s := range recorder.Ended() {
			if s.SpanKind() == trace.SpanKindServer {
				return s
			}
		}
		if time.Now().After(deadline) {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// serverSpans 等到 want 个服务端 span 结束, 最多 2 秒; 不够数时测试失败。
func serverSpans(t *testing.T, recorder *tracetest.SpanRecorder, want int) []sdktrace.ReadOnlySpan {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		var spans []sdktrace.ReadOnlySpan
		for _, s := range recorder.Ended() {
			if s.SpanKind() == trace.SpanKindServer {
				spans = append(spans, s)
			}
		}
		if len(spans) >= want {
			return spans
		}
		if time.Now().After(deadline) {
			t.Fatalf("应有 %d 个结束的服务端 span, 实际 %d", want, len(spans))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// markerLine 本文件里带 marker 注释的那一行的行号。
func markerLine(t *testing.T, marker string) int {
	t.Helper()
	src, err := os.ReadFile("recover_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(src), "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), "// "+marker) {
			return i + 1
		}
	}
	t.Fatalf("找不到 marker %q", marker)
	return 0
}

// stackFrame 调用栈里的一帧: 函数名与「文件:行」。
type stackFrame struct{ function, location string }

// parseStack 按运行时格式 (goroutine 行 + 每帧两行) 拆出各帧; 位置去掉「+0x偏移」。
func parseStack(stack string) []stackFrame {
	lines := strings.Split(strings.TrimSpace(stack), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "goroutine ") {
		return nil
	}
	var frames []stackFrame
	for i := 1; i+1 < len(lines); i += 2 {
		loc := strings.TrimSpace(lines[i+1])
		if j := strings.Index(loc, " +0x"); j >= 0 {
			loc = loc[:j]
		}
		frames = append(frames, stackFrame{function: lines[i], location: loc})
	}
	return frames
}

// spanProblems 检查服务端 span 记下了这次 panic: Error 状态, 一个三属性齐全的 exception 事件,
// 栈顶 (也是本仓的第一帧) 是出 panic 的那一行。返回不满足的各条 (空 = 全部满足)。
func spanProblems(t *testing.T, span sdktrace.ReadOnlySpan) []string {
	t.Helper()
	if span == nil {
		return []string{"没有结束的服务端 span"}
	}
	var problems []string
	if span.Status().Code != codes.Error {
		problems = append(problems, fmt.Sprintf("span 状态 = %v, 期望 Error", span.Status().Code))
	}
	var attrs map[string]string
	for _, ev := range span.Events() {
		if ev.Name != "exception" {
			continue
		}
		if attrs != nil {
			problems = append(problems, "记了不止一个 exception 事件")
		}
		attrs = map[string]string{}
		for _, kv := range ev.Attributes {
			attrs[string(kv.Key)] = kv.Value.AsString()
		}
	}
	if attrs == nil {
		return append(problems, "span 上没有 exception 事件")
	}
	if attrs["exception.type"] != "runtime.boundsError" {
		problems = append(problems, fmt.Sprintf("exception.type = %q", attrs["exception.type"]))
	}
	if !strings.Contains(attrs["exception.message"], "index out of range [3] with length 3") {
		problems = append(problems, fmt.Sprintf("exception.message = %q", attrs["exception.message"]))
	}
	frames := parseStack(attrs["exception.stacktrace"])
	wantLoc := "recover_test.go:" + strconv.Itoa(markerLine(t, "PANIC:title-on-page"))
	var firstOwn *stackFrame
	for i := range frames {
		if strings.HasPrefix(frames[i].function, "github.com/bukahou/geass/") {
			firstOwn = &frames[i]
			break
		}
	}
	switch {
	case len(frames) == 0:
		problems = append(problems, "exception.stacktrace 格式不对:\n"+attrs["exception.stacktrace"])
	case firstOwn == nil || !strings.HasSuffix(firstOwn.location, "/"+wantLoc):
		problems = append(problems, fmt.Sprintf("本仓的第一帧应在 %s, 实际 %+v\n%s", wantLoc, firstOwn, attrs["exception.stacktrace"]))
	case frames[0] != *firstOwn || !strings.HasPrefix(firstOwn.function, "github.com/bukahou/geass/pkg/server.titleOnPage("):
		problems = append(problems, fmt.Sprintf("栈顶应就是出错的 titleOnPage, 实际 %+v\n%s", frames[0], attrs["exception.stacktrace"]))
	}
	return problems
}

// ============ 测试 ============

// ⭐ 普通 HTTP 路由 (网关 REST 的样子) panic: 调用方拿到 500 + JSON 错误体, 服务端 span 记下异常,
// 栈顶是出错那一行, 有一条带同一栈的 ERROR 日志。
// 阳性对照: 同一请求经少了 withRecover 的链 —— 上面每一类断言都不成立 (连接被断开, span 上没有异常)。
func TestRecover_普通HTTP路由的panic(t *testing.T) {
	for _, c := range []struct {
		name    string
		chain   func(http.Handler, bool) http.Handler
		wantFix bool
	}{
		{"对照: 没有兜底", withoutRecover, false},
		{"有兜底", buildHandlerChain, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			recorder := installSpanRecorder(t)
			logs := captureLogsConcurrent(t)
			srv := startServer(t, c.chain(http.HandlerFunc(servePagedTitle), false))

			var problems []string
			resp, err := srv.Client().Get(srv.URL + "/api/v2/titles?page=3")
			if err != nil {
				problems = append(problems, "调用方没拿到响应: "+err.Error())
			} else {
				body, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusInternalServerError {
					problems = append(problems, fmt.Sprintf("状态码 %d, 期望 500", resp.StatusCode))
				}
				var errBody struct{ Code, Message string }
				if json.Unmarshal(body, &errBody) != nil || errBody.Code != "internal" || errBody.Message != panicResponseMessage {
					problems = append(problems, fmt.Sprintf("错误体 %q, 期望 code=internal 与固定文案", body))
				}
				if strings.Contains(string(body), "index out of range") {
					problems = append(problems, "错误体不该带 panic 的内容")
				}
			}
			span := endedServerSpan(t, recorder)
			problems = append(problems, spanProblems(t, span)...)

			var panicLog map[string]any
			for _, e := range logs.entries(t) {
				if e["msg"] == "处理请求时发生 panic" {
					panicLog = e
				}
			}
			switch {
			case panicLog == nil:
				problems = append(problems, "没有 panic 的 ERROR 日志")
			case panicLog["level"] != "ERROR" || panicLog["response_started"] != false ||
				panicLog["exception.type"] != "runtime.boundsError" || !strings.Contains(fmt.Sprint(panicLog["exception.stacktrace"]), "titleOnPage("):
				problems = append(problems, fmt.Sprintf("panic 日志字段不对: %v", panicLog))
			}

			if !c.wantFix {
				for _, p := range problems {
					t.Log("对照 (预期不成立): " + p)
				}
				if len(problems) < 3 {
					t.Fatalf("对照失效: 没有兜底时断言应大面积不成立, 实际只有 %d 条: %v", len(problems), problems)
				}
				return
			}
			for _, p := range problems {
				t.Error(p)
			}
		})
	}
}

// ⭐ Connect 处理函数 panic, 三种协议各自拿到协议内的 internal 错误 (而不是连接重置 / unknown):
//
//	Connect (JSON)  HTTP 500, code=internal
//	gRPC            HTTP 200 + grpc-status 13 (grpc-go 客户端拿到 codes.Internal)
//	gRPC-Web        HTTP 200 + grpc-status 13
//
// 网关 REST 的 POST JSON 在 ErrorWriter 眼里也是 Connect 一元请求, 同样是 500 + JSON。
// 阳性对照: 少了 withRecover 时一个都拿不到 internal。
func TestRecover_三种协议都拿到internal错误(t *testing.T) {
	for _, c := range []struct {
		name    string
		chain   func(http.Handler, bool) http.Handler
		wantFix bool
	}{
		{"对照: 没有兜底", withoutRecover, false},
		{"有兜底", buildHandlerChain, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			recorder := installSpanRecorder(t)
			mux := http.NewServeMux()
			mux.Handle(panicProcedure, connect.NewUnaryHandler(panicProcedure, panicRPC))
			mux.HandleFunc("POST /api/v2/titles", servePagedTitle)
			srv := startServer(t, c.chain(mux, false))
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			conn, err := grpc.NewClient(strings.TrimPrefix(srv.URL, "http://"), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()

			calls := []struct {
				protocol string
				call     func() (code, message string, httpStatus int)
			}{
				{"Connect (JSON)", func() (string, string, int) {
					return callConnect(ctx, srv.URL, connect.WithProtoJSON())
				}},
				{"gRPC-Web", func() (string, string, int) {
					return callConnect(ctx, srv.URL, connect.WithGRPCWeb())
				}},
				{"gRPC (connect 客户端)", func() (string, string, int) {
					return callConnect(ctx, srv.URL, connect.WithGRPC())
				}},
				{"gRPC (grpc-go 客户端)", func() (string, string, int) {
					err := conn.Invoke(ctx, panicProcedure, &emptypb.Empty{}, &emptypb.Empty{})
					st := grpcstatus.Convert(err)
					if st.Code() == grpccodes.Internal {
						return "internal", st.Message(), 0
					}
					return st.Code().String(), st.Message(), 0
				}},
				{"REST POST JSON", func() (string, string, int) {
					req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/api/v2/titles?page=3", strings.NewReader("{}"))
					req.Header.Set("Content-Type", "application/json")
					resp, err := srv.Client().Do(req)
					if err != nil {
						return "transport: " + err.Error(), "", 0
					}
					defer func() { _ = resp.Body.Close() }()
					var errBody struct{ Code, Message string }
					_ = json.NewDecoder(resp.Body).Decode(&errBody)
					return errBody.Code, errBody.Message, resp.StatusCode
				}},
			}
			wantStatus := map[string]int{"Connect (JSON)": 500, "gRPC-Web": 200, "gRPC (connect 客户端)": 200, "REST POST JSON": 500}
			got := 0
			for _, call := range calls {
				code, message, status := call.call()
				ok := code == "internal" && message == panicResponseMessage
				if want, has := wantStatus[call.protocol]; has && status != want {
					ok = false
				}
				t.Logf("%s: code=%s message=%q http=%d", call.protocol, code, message, status)
				if ok {
					got++
				} else if c.wantFix {
					t.Errorf("%s: code=%s message=%q http=%d, 期望 internal + 固定文案 (http %d)", call.protocol, code, message, status, wantStatus[call.protocol])
				}
			}
			if !c.wantFix {
				if got != 0 {
					t.Fatalf("对照失效: 没有兜底时仍有 %d 种协议拿到了 internal", got)
				}
				return
			}
			// 每次调用的服务端 span 都记下了异常, 栈顶是出错那一行
			spans := serverSpans(t, recorder, len(calls))
			for _, span := range spans {
				for _, p := range spanProblems(t, span) {
					t.Errorf("%s: %s", span.Name(), p)
				}
			}
		})
	}
}

// callConnect 用 connect 客户端 (按 opts 选协议) 调一次会 panic 的处理函数, 返回错误码、文案与 HTTP 状态码。
func callConnect(ctx context.Context, baseURL string, opts ...connect.ClientOption) (code, message string, httpStatus int) {
	var status int
	httpClient := h2cClient()
	httpClient.Transport = roundTripRecorder{next: httpClient.Transport, status: &status}
	client := connect.NewClient[emptypb.Empty, emptypb.Empty](httpClient, baseURL+panicProcedure, opts...)
	_, err := client.CallUnary(ctx, connect.NewRequest(&emptypb.Empty{}))
	if err == nil {
		return "ok", "", status
	}
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Code().String(), ce.Message(), status
	}
	return "unknown", err.Error(), status
}

// roundTripRecorder 记下响应的 HTTP 状态码 (connect 客户端不对外给)。
type roundTripRecorder struct {
	next   http.RoundTripper
	status *int
}

func (r roundTripRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := r.next.RoundTrip(req)
	if resp != nil {
		*r.status = resp.StatusCode
	}
	return resp, err
}

// ourException span 上本中间件记的那个 exception 事件 (带 exception.stacktrace 的; 没有返回 nil)。
//
// ⚠️ 只认带栈的: OTel SDK 的 span.End 在 defer 里碰上还在进行的 panic 时, 自己也会补一个 exception 事件
// (只有 type 与 message, 不带栈) 再继续 panic —— 继续 panic 的两种情形 (ErrAbortHandler、响应已开始后中止) 都会有它。
func ourException(span sdktrace.ReadOnlySpan) map[string]string {
	for _, ev := range span.Events() {
		if ev.Name != "exception" {
			continue
		}
		attrs := map[string]string{}
		for _, kv := range ev.Attributes {
			attrs[string(kv.Key)] = kv.Value.AsString()
		}
		if attrs["exception.stacktrace"] != "" {
			return attrs
		}
	}
	return nil
}

// 响应头已经发出后才 panic: 状态码改不了, 改为中止响应 —— 调用方读响应体时出错 (而不是读到一个
// 被截断却「完整」的 200); span 照样记下异常 (栈顶仍是出错行), 日志标出 response_started。
func TestRecover_响应已开始时中止响应(t *testing.T) {
	recorder := installSpanRecorder(t)
	logs := captureLogsConcurrent(t)
	srv := startServer(t, buildHandlerChain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "前半段")
		w.(http.Flusher).Flush()
		servePagedTitle(w, r)
	}), false))

	resp, err := srv.Client().Get(srv.URL + "/api/v2/titles?page=3")
	if err != nil {
		t.Fatalf("响应头已发出, 应能拿到响应: %v", err)
	}
	_, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr == nil {
		t.Error("读响应体应当出错 (响应被中止), 实际读完了")
	}
	span := endedServerSpan(t, recorder)
	if span == nil {
		t.Fatal("没有服务端 span")
	}
	if span.Status().Code != codes.Error {
		t.Errorf("span 状态 = %v, 期望 Error", span.Status().Code)
	}
	ex := ourException(span)
	wantLoc := "recover_test.go:" + strconv.Itoa(markerLine(t, "PANIC:title-on-page"))
	if frames := parseStack(ex["exception.stacktrace"]); len(frames) == 0 || !strings.HasSuffix(frames[0].location, "/"+wantLoc) {
		t.Errorf("应记下栈顶在 %s 的异常, 实际 %v", wantLoc, ex)
	}
	found := false
	for _, e := range logs.entries(t) {
		if e["msg"] == "处理请求时发生 panic" && e["response_started"] == true {
			found = true
		}
	}
	if !found {
		t.Error("应有一条 response_started=true 的 panic 日志")
	}
}

// http.ErrAbortHandler 是主动中止响应的约定, 不是故障: 原样继续 panic (net/http 断开且不打栈);
// 本中间件不记异常、不标 Error、不打日志 (SDK 在 span.End 里补的那个不带栈的事件不归这里管, 见 ourException)。
func TestRecover_ErrAbortHandler原样放行(t *testing.T) {
	recorder := installSpanRecorder(t)
	logs := captureLogsConcurrent(t)
	srv := startServer(t, buildHandlerChain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}), false))

	resp, err := srv.Client().Get(srv.URL + "/api/v2/abort")
	if err == nil {
		_ = resp.Body.Close()
		t.Errorf("应当中止响应, 实际拿到 %d", resp.StatusCode)
	}
	span := endedServerSpan(t, recorder)
	if span == nil {
		t.Fatal("没有服务端 span")
	}
	if ex := ourException(span); ex != nil {
		t.Errorf("不该记异常: %v", ex)
	}
	if span.Status().Code == codes.Error {
		t.Errorf("不该标 Error: %v", span.Status())
	}
	for _, e := range logs.entries(t) {
		if e["msg"] == "处理请求时发生 panic" {
			t.Errorf("不该打 panic 日志: %v", e)
		}
	}
}
