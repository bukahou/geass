package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	otelx "github.com/bukahou/geass/pkg/otel"
)

// TestTracingPropagation 验证【跨服务链路能否串起来】——本次埋点的核心命题。
//
// 它在单进程内模拟一次真实的服务间调用:
//
//	调用方 (如 gateway) --otelx.NewHTTPClient--> 被调方 (如 media, 用 withTracing 包装)
//
// 断言两件事, 缺任一 APM 的瀑布图与拓扑图都会失效:
//  1. 两侧 span 属于【同一条 trace】(TraceID 相同)
//  2. 被调方 SERVER span 的 ParentSpanID == 调用方 CLIENT span 的 SpanID
//
// 若 pkg/otel.Init 忘记 SetTextMapPropagator, 本测试会失败于第 1 条 ——
// 那正是最隐蔽的失败模式: 线上"有数据但链路断成一跳一条"。
func TestTracingPropagation(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	// 与 pkg/otel.Init 中保持一致; 不设置则 header 既不注入也不提取。
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	// 被调方: 用生产代码里同一个 withTracing 包装。
	//
	// ⚠️ 必须开 h2c —— 生产的 pkg/server/nethttp 就是这么配的, 而 otelx.NewHTTPClient
	// 现在是 h2c-only (见该函数注释里的取舍说明)。若这里只起 HTTP/1.1 服务端,
	// 会报 "http2: frame too large, note that the frame header looked like an HTTP/1.1 header"。
	// 这不是测试的毛病, 恰恰是它在忠实反映生产的协议约束。
	downstream := httptest.NewUnstartedServer(withTracing(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) },
	), false))
	downstreamProtocols := new(http.Protocols)
	downstreamProtocols.SetUnencryptedHTTP2(true)
	downstream.Config.Protocols = downstreamProtocols
	downstream.Start()
	t.Cleanup(downstream.Close)

	// 调用方: 用生产代码里同一个 NewHTTPClient
	client := otelx.NewHTTPClient(5 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		downstream.URL+"/geass.media.anime.v1.AnimeService/GetByID", nil)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	_ = resp.Body.Close()

	provider.ForceFlush(context.Background())

	var clientSpan, serverSpan sdktrace.ReadOnlySpan
	for _, s := range recorder.Ended() {
		switch s.SpanKind() {
		case trace.SpanKindClient:
			clientSpan = s
		case trace.SpanKindServer:
			serverSpan = s
		}
	}
	if clientSpan == nil {
		t.Fatal("没有产生 CLIENT span —— 出站 client 未被 instrument")
	}
	if serverSpan == nil {
		t.Fatal("没有产生 SERVER span —— withTracing 未生效")
	}

	// ① 同一条 trace
	if clientSpan.SpanContext().TraceID() != serverSpan.SpanContext().TraceID() {
		t.Errorf("TraceID 不一致, 链路断裂:\n  client=%s\n  server=%s",
			clientSpan.SpanContext().TraceID(), serverSpan.SpanContext().TraceID())
	}
	// ② 父子关系正确 —— AtlHyper 靠它还原瀑布图与推导拓扑边
	if serverSpan.Parent().SpanID() != clientSpan.SpanContext().SpanID() {
		t.Errorf("ParentSpanID 不匹配:\n  server.parent=%s\n  client.span  =%s",
			serverSpan.Parent().SpanID(), clientSpan.SpanContext().SpanID())
	}
	// ③ span name 必须带路径, 否则 APM 里所有接口混在一起无法区分
	want := "POST /geass.media.anime.v1.AnimeService/GetByID"
	if serverSpan.Name() != want {
		t.Errorf("SERVER span name 不符:\n  实际=%q\n  期望=%q", serverSpan.Name(), want)
	}
}

// TestHealthCheckFiltered 验证健康检查不产生 span。
//
// kubelet 按秒级频率打 /health, 不过滤会淹没真实业务链路。
func TestHealthCheckFiltered(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	srv := httptest.NewServer(withTracing(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) },
	), false))
	t.Cleanup(srv.Close)

	for _, path := range []string{healthPath, "/api/anime/detail"} {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatalf("请求 %s 失败: %v", path, err)
		}
		_ = resp.Body.Close()
	}
	// CORS 预检同样不该产生 span —— 它曾占 trace 列表近一半
	req, err := http.NewRequest(http.MethodOptions, srv.URL+"/api/anime/detail", nil)
	if err != nil {
		t.Fatalf("构造 OPTIONS 请求失败: %v", err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("OPTIONS 请求失败: %v", err)
	}
	_ = resp.Body.Close()
	provider.ForceFlush(context.Background())

	for _, s := range recorder.Ended() {
		if s.Name() == "GET "+healthPath {
			t.Errorf("%s 不应产生 span, 实际产生了: %s", healthPath, s.Name())
		}
		if strings.HasPrefix(s.Name(), http.MethodOptions+" ") {
			t.Errorf("CORS 预检不应产生 span, 实际产生了: %s", s.Name())
		}
	}
	if len(recorder.Ended()) != 1 {
		t.Errorf("应只有业务请求产生 1 个 span, 实际 %d 个", len(recorder.Ended()))
	}
}
