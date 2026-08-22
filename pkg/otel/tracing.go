package otel

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// newTracerProvider 装配 TracerProvider 并设为全局, 同时设置 W3C propagator。
//
// 设为全局是必要的: pkg/server 的 otelhttp.NewHandler 与本包 NewHTTPClient 的
// otelhttp.NewTransport 都读【全局】provider, 而不直接依赖本包。
func newTracerProvider(ctx context.Context, res *resource.Resource) (*sdktrace.TracerProvider, error) {
	exporter, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("创建 OTLP trace exporter 失败: %w", err)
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
	// 业务上下文 (当前未使用, 一并装上以免日后再改这里)。
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return provider, nil
}
