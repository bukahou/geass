package otel

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	otelapi "go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	collogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	"google.golang.org/grpc"
)

// serveOneOtelHTTPRequest 经 otelhttp 的入站与出站埋点各走一次 (生产里 pkg/server 与 NewHTTPClient 就是这两个)。
func serveOneOtelHTTPRequest(t *testing.T, opts ...otelhttp.Option) {
	t.Helper()
	srv := httptest.NewServer(otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), "test", opts...))
	defer srv.Close()
	client := &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport, opts...)}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}

// collectMetricNames 收一次, 返回 scope → 指标名。
func collectMetricNames(t *testing.T, reader sdkmetric.Reader) map[string][]string {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			out[sm.Scope.Name] = append(out[sm.Scope.Name], m.Name)
		}
	}
	return out
}

// ⭐ otelhttp 读全局 MeterProvider, 装上指标后入站 / 出站会自动多出 5 个 HTTP 直方图。
// 本批只上报运行时与连接池: 按 otelhttp 的 scope 整个丢掉。
func TestMeterProvider_丢弃otelhttp指标(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(append(meterProviderOptions(resource.Empty()), sdkmetric.WithReader(reader))...)
	t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })

	serveOneOtelHTTPRequest(t, otelhttp.WithMeterProvider(mp))
	// 别的 scope 不受影响
	counter, err := mp.Meter("geass-test").Int64Counter("geass.test.count")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(context.Background(), 1)

	got := collectMetricNames(t, reader)
	if names := got[otelhttp.ScopeName]; len(names) > 0 {
		t.Errorf("otelhttp 的指标应被丢弃, 实际收到 %v", names)
	}
	if len(got["geass-test"]) != 1 {
		t.Errorf("其他 scope 的指标应照常收到, 实际 %v", got)
	}
}

// 阳性对照: 不加视图时, 同样一次请求必然收到 otelhttp 的指标 —— 证明上一条的「没有」是视图丢的。
func TestMeterProvider_阳性对照_不加视图时otelhttp指标可见(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })

	serveOneOtelHTTPRequest(t, otelhttp.WithMeterProvider(mp))

	names := collectMetricNames(t, reader)[otelhttp.ScopeName]
	want := map[string]bool{"http.server.request.duration": false, "http.client.request.duration": false}
	for _, n := range names {
		if _, ok := want[n]; ok {
			want[n] = true
		}
	}
	for n, seen := range want {
		if !seen {
			t.Errorf("不加视图时应收到 %s, 实际 %v", n, names)
		}
	}
}

// ============ 端到端: Init → OTLP 指标上报 → 收到 ============

type fakeMetricsCollector struct {
	colmetrics.UnimplementedMetricsServiceServer
	mu       sync.Mutex
	received []*metricspb.ResourceMetrics
}

func (c *fakeMetricsCollector) Export(_ context.Context, req *colmetrics.ExportMetricsServiceRequest) (*colmetrics.ExportMetricsServiceResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.received = append(c.received, req.GetResourceMetrics()...)
	return &colmetrics.ExportMetricsServiceResponse{}, nil
}

func (c *fakeMetricsCollector) all() []*metricspb.ResourceMetrics {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*metricspb.ResourceMetrics(nil), c.received...)
}

// startFakeMetricsCollector 起一个同时收日志与指标的 OTLP gRPC 服务端。
func startFakeMetricsCollector(t *testing.T) (*fakeMetricsCollector, string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	metrics := &fakeMetricsCollector{}
	srv := grpc.NewServer()
	colmetrics.RegisterMetricsServiceServer(srv, metrics)
	collogs.RegisterLogsServiceServer(srv, &fakeCollector{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return metrics, lis.Addr().String()
}

// restoreGlobalMeterProvider: Init 会设全局 MeterProvider, 测试结束换回 no-op, 不影响别的测试。
func restoreGlobalMeterProvider(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { otelapi.SetMeterProvider(noop.NewMeterProvider()) })
}

func resourceAttr(attrs []*commonpb.KeyValue, key string) string {
	for _, kv := range attrs {
		if kv.GetKey() == key {
			return kv.GetValue().GetStringValue()
		}
	}
	return ""
}

// ⭐ 名单含 metrics: Go 运行时指标经 OTLP 上报 (新名 go.*), HTTP 指标不报;
// resource 带 service.instance.id (区分同一服务的各个副本), 并读 OTEL_RESOURCE_ATTRIBUTES。
func TestInit_metrics端到端(t *testing.T) {
	resetInstrumentations(t)
	restoreGlobalMeterProvider(t)
	restore := slog.Default()
	t.Cleanup(func() { slog.SetDefault(restore) })

	collector, addr := startFakeMetricsCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+addr)
	t.Setenv("OTEL_SERVICE_NAME", "geass-test")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "k8s.pod.name=geass-test-pod-0")
	t.Setenv(instrumentEnv, "metrics")

	shutdown, err := Init(context.Background())
	if err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	// 走全局 provider, 与生产 (pkg/server 不传 provider) 同形
	serveOneOtelHTTPRequest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown 失败: %v", err)
	}

	got := collector.all()
	if len(got) == 0 {
		t.Fatal("Collector 未收到任何指标 —— MeterProvider 装配或 flush 有问题")
	}
	res := got[0].GetResource().GetAttributes()
	if v := resourceAttr(res, "service.name"); v != "geass-test" {
		t.Errorf("service.name = %q, 期望 geass-test", v)
	}
	if v := resourceAttr(res, "service.instance.id"); v == "" {
		t.Error("resource 缺 service.instance.id")
	}
	if v := resourceAttr(res, "k8s.pod.name"); v != "geass-test-pod-0" {
		t.Errorf("k8s.pod.name = %q, 期望读自 OTEL_RESOURCE_ATTRIBUTES", v)
	}

	seen := map[string]bool{}
	for _, rm := range got {
		for _, sm := range rm.GetScopeMetrics() {
			if sm.GetScope().GetName() == otelhttp.ScopeName {
				t.Errorf("不应上报 otelhttp 的指标, 收到 %d 个", len(sm.GetMetrics()))
			}
			for _, m := range sm.GetMetrics() {
				seen[m.GetName()] = true
			}
		}
	}
	for _, name := range []string{"go.goroutine.count", "go.memory.used", "go.memory.gc.goal"} {
		if !seen[name] {
			t.Errorf("缺运行时指标 %s, 收到 %v", name, seen)
		}
	}
	for name := range seen {
		if len(name) > 11 && name[:11] == "runtime.go." {
			t.Errorf("不应出旧名 %s", name)
		}
	}
}

// 名单不含 metrics: 不装 MeterProvider, 全局保持 no-op (零开销, 连接池指标的回调也不会被调)。
func TestInit_不开metrics时不装MeterProvider(t *testing.T) {
	resetInstrumentations(t)
	restoreGlobalMeterProvider(t)
	otelapi.SetMeterProvider(noop.NewMeterProvider())
	restore := slog.Default()
	t.Cleanup(func() { slog.SetDefault(restore) })

	_, addr := startFakeMetricsCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+addr)
	t.Setenv(instrumentEnv, "db")
	shutdown, err := Init(context.Background())
	if err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	if _, isSDK := otelapi.GetMeterProvider().(*sdkmetric.MeterProvider); isSDK {
		t.Error("名单不含 metrics, 却装了 SDK MeterProvider")
	}
}
