// Package otel 是跨服务共享的 OpenTelemetry 分布式追踪初始化。
//
// 目标: 让 6 个服务产出规范的 OTel span, 由集群内的 OTel Collector 收集,
// 最终在 AtlHyper 的 APM 页面还原成调用链路图。
//
// 设计要点:
//
//	① Facade 单入口 —— 对外只有 Init(), 内部装配 (resource / exporter /
//	   processor / provider / propagator) 全部隐藏。跟 pkg/server.Run() 同风格。
//
//	② 配置走 OTel 标准环境变量 (OTEL_SERVICE_NAME / OTEL_EXPORTER_OTLP_ENDPOINT),
//	   本包不定义任何 GEASS_* 变量。理由: 这些变量由 OTel 规范定义、SDK 自动解析,
//	   零解析代码; 且保持厂商中立 —— 以后换 Jaeger / Tempo / Datadog 只改 endpoint。
//
//	③ 未配置 endpoint 时返回 no-op 而非报错。可观测性缺失是"降级", 不该让业务起不来;
//	   本地 go run 和 devstack 因此无需依赖 Collector。
//
// 本包只负责【初始化 SDK 并设为全局】。实际产生 span 的是:
//   - 入站: pkg/server.Run() 里的 otelhttp.NewHandler (读全局 TracerProvider)
//   - 出站: 本包 NewHTTPClient() 构造的 client
//
// 两者都通过【全局】TracerProvider 与本包协作, 而非直接 import,
// 这样 pkg/server 不必依赖 pkg/otel, 各自职责单一。
package otel

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// endpointEnv 是 OTLP 上报地址的标准环境变量名。
// 未设置 = 不启用追踪 (见 Init 的 no-op 分支)。
const endpointEnv = "OTEL_EXPORTER_OTLP_ENDPOINT"

// Init 初始化全局 TracerProvider 与 Propagator, 返回关停函数。
//
// 返回的 shutdown 必须被调用 (通常 defer 在 main 里), 否则 BatchSpanProcessor
// 缓冲区里尚未导出的 span 会在进程退出时全部丢失 —— 这正是"最后几个请求
// 在链路里查不到"的典型原因。
//
// 环境变量:
//
//	OTEL_EXPORTER_OTLP_ENDPOINT   上报地址, 如 http://otel-collector.atlhyper.svc:4317
//	                              未设置则整个追踪不启用 (返回 no-op shutdown, err 为 nil)
//	                              scheme 为 http:// 时 SDK 自动用非 TLS 连接
//	OTEL_SERVICE_NAME             服务名, 决定 APM 页面上的服务标识与拓扑图节点名
//	OTEL_RESOURCE_ATTRIBUTES      追加资源属性 (可选)
//
// 采样: Phase 1 全采样 (SDK 默认 ParentBased(AlwaysSample))。
// 当前流量规模下全采样成本可忽略, 而验证链路完整性需要每条 trace 都在。
func Init(ctx context.Context) (func(context.Context) error, error) {
	endpoint := os.Getenv(endpointEnv)
	if endpoint == "" {
		slog.Info("OTel 追踪未启用", "reason", endpointEnv+" 未设置")
		return func(context.Context) error { return nil }, nil
	}

	// resource 描述"谁在产生这些 span"。WithFromEnv 会读取 OTEL_SERVICE_NAME
	// 与 OTEL_RESOURCE_ATTRIBUTES; WithTelemetrySDK 补上 SDK 名称与版本。
	// 注: pod / namespace / node 等 K8s 属性由 Collector 的 k8sattributes
	// processor 统一补齐, 应用侧不必也不应自己猜。
	res, err := resource.New(ctx,
		resource.WithFromEnv(),
		resource.WithTelemetrySDK(),
	)
	if err != nil {
		return nil, fmt.Errorf("构造 OTel resource 失败: %w", err)
	}

	exporter, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("创建 OTLP exporter 失败: %w", err)
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(provider)

	// ⚠️ 必须显式设置 —— Go SDK 的默认 propagator 是 no-op。
	//
	// 不设置的失败方式极具迷惑性: 每个服务都在产生 span, ClickHouse 里也有数据,
	// 看起来"接入成功了"; 但 traceparent 既不注入也不提取, 于是每一跳都开一条
	// 新 trace, ParentSpanId 永远为空。结果是瀑布图只有一层、服务拓扑图推导不出
	// 任何调用边 —— APM 的核心功能全部失效。
	//
	// TraceContext 是 W3C 标准 (traceparent header), Baggage 用于跨服务传递
	// 业务上下文 (Phase 1 未使用, 一并装上以免日后再改这里)。
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	slog.Info("OTel 追踪已启用",
		"endpoint", endpoint,
		"service_name", os.Getenv("OTEL_SERVICE_NAME"),
	)

	return provider.Shutdown, nil
}
