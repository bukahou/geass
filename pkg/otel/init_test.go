package otel

import (
	"context"
	"log/slog"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	collogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	"google.golang.org/grpc"
)

// fakeCollector 是一个最小的 OTLP logs 接收端, 用来做端到端验证。
//
// 它存在的理由: 单元测试只能证明 handler 与 provider 各自正确, 而 Init() 里
// 还有一整套装配 (env 解析 → resource → exporter → provider → SetDefault)。
// 那部分只有真的把日志从进程里发出去、再从网络另一端收到, 才算验证过。
type fakeCollector struct {
	collogs.UnimplementedLogsServiceServer
	mu       sync.Mutex
	received []*logspb.ResourceLogs
}

func (c *fakeCollector) Export(_ context.Context, req *collogs.ExportLogsServiceRequest) (*collogs.ExportLogsServiceResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.received = append(c.received, req.GetResourceLogs()...)
	return &collogs.ExportLogsServiceResponse{}, nil
}

func (c *fakeCollector) all() []*logspb.ResourceLogs {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*logspb.ResourceLogs(nil), c.received...)
}

// startFakeCollector 在随机端口起一个 OTLP gRPC 服务端, 返回其地址。
func startFakeCollector(t *testing.T) (*fakeCollector, string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	collector := &fakeCollector{}
	srv := grpc.NewServer()
	collogs.RegisterLogsServiceServer(srv, collector)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return collector, lis.Addr().String()
}

// TestInitEndToEnd 验证完整链路: Init 装配 → slog 默认 logger → OTLP 上报 → 收到。
//
// 同时覆盖两件单测证明不了的事:
//   - Init 确实把 slog 默认 logger 换成了 fan-out 版本 (调用方无需自己 SetDefault)
//   - shutdown 会 flush BatchProcessor —— 否则进程退出前的日志全丢 (文档坑 3)
func TestInitEndToEnd(t *testing.T) {
	collector, addr := startFakeCollector(t)

	// endpoint 用 http:// scheme, SDK 会自动走非 TLS —— 与生产配置同形
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+addr)
	t.Setenv("OTEL_SERVICE_NAME", "geass-test")

	restore := slog.Default()
	t.Cleanup(func() { slog.SetDefault(restore) })

	shutdown, err := Init(context.Background())
	if err != nil {
		t.Fatalf("Init 失败: %v", err)
	}

	// 关键: 用【包级】slog, 证明 Init 已接管默认 logger
	slog.Info("端到端验证", "port", 9002)

	// shutdown 触发 flush; 不 flush 的话 BatchProcessor 默认要等 1 秒才发
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown 失败: %v", err)
	}

	resourceLogs := collector.all()
	if len(resourceLogs) == 0 {
		t.Fatal("Collector 未收到任何日志 —— Init 装配或 flush 有问题")
	}

	// ① resource 上必须有 service.name (平台侧的 ServiceName 列由它来)
	var serviceName string
	for _, attr := range resourceLogs[0].GetResource().GetAttributes() {
		if attr.GetKey() == "service.name" {
			serviceName = attr.GetValue().GetStringValue()
		}
	}
	if serviceName != "geass-test" {
		t.Errorf("resource service.name = %q, 期望 geass-test", serviceName)
	}

	// ② 日志本体与契约字段
	var found bool
	for _, rl := range resourceLogs {
		for _, sl := range rl.GetScopeLogs() {
			if sl.GetScope().GetName() != "geass-test" {
				t.Errorf("ScopeName = %q, 期望服务名 geass-test", sl.GetScope().GetName())
			}
			for _, rec := range sl.GetLogRecords() {
				if rec.GetBody().GetStringValue() != "端到端验证" {
					continue
				}
				found = true
				if rec.GetSeverityText() != "INFO" {
					t.Errorf("SeverityText = %q, 期望 INFO", rec.GetSeverityText())
				}
				var portOK bool
				for _, kv := range rec.GetAttributes() {
					if kv.GetKey() == "port" {
						portOK = kv.GetValue().GetIntValue() == 9002
					}
				}
				if !portOK {
					t.Error("port 属性丢失或未保持整数类型")
				}
			}
		}
	}
	if !found {
		t.Error("未在上报数据中找到目标日志")
	}
}

// TestInitNoEndpointStillSetsDefault 验证 no-op 分支也接管 slog 默认 logger。
//
// 这一点容易漏: 若 no-op 分支直接 return 而不 SetDefault, 本地开发就会退回
// slog 内置的 text handler —— 与生产的 JSON 格式不一致, 且 6 个 main 已经
// 不再自己设置了, 没人兜底。
func TestInitNoEndpointStillSetsDefault(t *testing.T) {
	os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")

	restore := slog.Default()
	t.Cleanup(func() { slog.SetDefault(restore) })

	shutdown, err := Init(context.Background())
	if err != nil {
		t.Fatalf("no-op 分支不应返回错误: %v", err)
	}
	if shutdown == nil {
		t.Fatal("no-op 分支必须返回可调用的 shutdown")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Errorf("no-op shutdown 不应出错: %v", err)
	}

	// 默认 logger 必须是 JSON handler (而非 slog 内置 text)
	if _, ok := slog.Default().Handler().(*slog.JSONHandler); !ok {
		t.Errorf("no-op 分支未设置 JSON handler, 实际类型 %T", slog.Default().Handler())
	}
}
