package otel

import (
	"context"
	"fmt"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

// newMeterProvider 装配 MeterProvider 并设为全局, 再启动 Go 运行时指标 (名单含 metrics 时由 Init 调用)。
//
// 上报的指标:
//   - Go 运行时: contrib 的 runtime 埋点, 出 OTel 语义约定的新名 go.* (go.goroutine.count、go.memory.used …)
//   - 数据库连接池: pkg/gormdb 按语义约定 db.client.connection.* 自己报 (读全局 provider)
//
// 导出周期与地址都走标准环境变量 (SDK 自动解析): OTEL_METRIC_EXPORT_INTERVAL (默认 60 秒)、
// OTEL_EXPORTER_OTLP_ENDPOINT (与追踪、日志同一个)。累计制 (SDK 默认)。
//
// 设为全局是必要的: pkg/gormdb 的连接池指标读【全局】provider, 不直接依赖本包的 provider。
func newMeterProvider(ctx context.Context, res *resource.Resource) (*sdkmetric.MeterProvider, error) {
	exporter, err := otlpmetricgrpc.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("创建 OTLP metric exporter 失败: %w", err)
	}
	provider := sdkmetric.NewMeterProvider(append(
		meterProviderOptions(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter)),
	)...)
	otel.SetMeterProvider(provider)

	if err := runtime.Start(runtime.WithMeterProvider(provider)); err != nil {
		_ = provider.Shutdown(ctx)
		return nil, fmt.Errorf("启动 Go 运行时指标失败: %w", err)
	}
	return provider, nil
}

// meterProviderOptions 是 provider 除导出方式之外的全部设置 (测试换成内存 reader 时共用这一份)。
func meterProviderOptions(res *resource.Resource) []sdkmetric.Option {
	return []sdkmetric.Option{
		sdkmetric.WithResource(res),
		sdkmetric.WithView(dropHTTPMetrics),
	}
}

// dropHTTPMetrics 丢掉 otelhttp 自动出的 HTTP 指标。
//
// otelhttp 在构造时读【全局】MeterProvider, 所以一装上指标, pkg/server 的入站埋点与
// NewHTTPClient 的出站埋点就会各自多出直方图 (http.server.request.duration、
// http.client.request.duration 与几个请求 / 响应体大小)。序列数 = 路由 × 方法 × 状态码,
// 比运行时指标多一个数量级, 而请求速率、错误率、延迟平台已从链路算出, 这里不重复上报。
// 以后要用, 删掉这个视图即可。
var dropHTTPMetrics = sdkmetric.NewView(
	sdkmetric.Instrument{Scope: instrumentation.Scope{Name: otelhttp.ScopeName}},
	sdkmetric.Stream{Aggregation: sdkmetric.AggregationDrop{}},
)
