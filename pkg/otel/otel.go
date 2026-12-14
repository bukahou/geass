// Package otel 是跨服务共享的 OpenTelemetry 初始化 (追踪 + 日志)。
//
// 目标: 让 6 个服务产出规范的 OTel 信号, 由集群内的 OTel Collector 收集,
// 最终在 AtlHyper 的 APM / 日志页面还原成调用链路与结构化日志。
//
// 设计要点:
//
//	① Facade 单入口 —— 对外只有 Init(), 内部装配 (resource / exporter /
//	   processor / provider / propagator / slog handler) 全部隐藏。
//	   跟 pkg/server.Run() 同风格。
//
//	② 配置优先走 OTel 标准环境变量 (OTEL_SERVICE_NAME / OTEL_EXPORTER_OTLP_ENDPOINT /
//	   OTEL_METRIC_EXPORT_INTERVAL …)。理由: 这些变量由 OTel 规范定义、SDK 自动解析,
//	   零解析代码; 且保持厂商中立 —— 以后换 Jaeger / Tempo / Datadog 只改 endpoint。
//	   标准里没有的才用 GEASS_*: 日志级别 (GEASS_LOG_LEVEL, 见 logging.go) 与
//	   额外埋点的允许名单 (GEASS_OTEL_INSTRUMENT, 见 instrument.go)。
//
//	③ 未配置 endpoint 时返回 no-op 而非报错。可观测性缺失是"降级", 不该让业务起不来;
//	   本地 go run 和 devstack 因此无需依赖 Collector。
//
//	④ 追踪与日志【共用同一个 resource】。service.name 必须一致, 否则平台侧
//	   APM 实体与日志实体对不上, 无法做 trace ↔ log 关联。
//
// 本包只负责【初始化 SDK 并设为全局】。实际产生信号的是:
//   - 入站 span: pkg/server.Run() 里的 otelhttp.NewHandler (读全局 TracerProvider)
//   - 出站 span: 本包 NewHTTPClient() 构造的 client
//   - 日志:      本包设置的 slog 默认 logger (fan-out 到 stdout + OTLP)
//
// 前两者通过【全局】TracerProvider 与本包协作, 而非直接 import,
// 这样 pkg/server 不必依赖 pkg/otel, 各自职责单一。
package otel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
)

// endpointEnv 是 OTLP 上报地址的标准环境变量名。
// 未设置 = 追踪与日志上报都不启用 (见 Init 的 no-op 分支)。
const endpointEnv = "OTEL_EXPORTER_OTLP_ENDPOINT"

// serviceNameEnv 是服务名的标准环境变量名。
// 它同时决定: APM 拓扑图节点名 / 日志的 ServiceName 列 / 日志 scope 名。
const serviceNameEnv = "OTEL_SERVICE_NAME"

// serviceVersion 是镜像标签 (如 dev-1a2b3c4 / v1.0.0-1a2b3c4), 构建时写入:
//
//	go build -ldflags "-X github.com/bukahou/geass/pkg/otel.serviceVersion=<标签>"
//
// (deploy/docker/Dockerfile 的 ARG VERSION, 由 release.yml 传入, 与镜像标签同一个字符串)。
// 编译进二进制, 而不是走部署清单的环境变量: 清单与实际镜像可能不一致, 二进制自己不会。
var serviceVersion string

// unknownVersion 是没写入版本号 (本地 go run / go test) 时上报的值 ——
// 一眼看得出不是某次构建, 不冒充版本。
const unknownVersion = "unknown"

// resolvedServiceVersion 返回要上报的 service.version。
func resolvedServiceVersion() string {
	if v := strings.TrimSpace(serviceVersion); v != "" {
		return v
	}
	return unknownVersion
}

// Init 初始化 OTel 追踪与日志, 并把 slog 默认 logger 换成 fan-out 版本, 返回关停函数。
//
// # 它同时是"设置 slog 默认 logger"的唯一入口
//
// 各 cmd/*/main.go 不再自己 slog.SetDefault —— 因为默认 logger 是否要 fan-out
// 到 OTLP, 取决于本函数内部才知道的 LoggerProvider 是否装配成功。两处各设一次
// 必然漂移, 所以收口到这里。no-op 分支同样会设置 (纯 stdout JSON), 保证
// 无论是否接 Collector, 日志格式都一致。
//
// # shutdown 必须被调用
//
// 通常 defer 在 main 里。不调用的话, 两个 BatchProcessor 缓冲区里尚未导出的
// span 与日志会在进程退出时全部丢失 —— 而进程退出前的最后几条往往正是
// 最需要的错误现场。
//
// 环境变量:
//
//	OTEL_EXPORTER_OTLP_ENDPOINT   上报地址, 如 http://otel-collector.atlhyper.svc:4317
//	                              未设置则追踪与日志上报都不启用 (err 为 nil)
//	                              scheme 为 http:// 时 SDK 自动用非 TLS 连接
//	OTEL_SERVICE_NAME             服务名, 决定 APM 节点名 / 日志 ServiceName / scope 名
//	OTEL_RESOURCE_ATTRIBUTES      追加资源属性 (可选), 如 service.namespace=geass-v3
//	GEASS_OTEL_INSTRUMENT         额外埋点的允许名单 (可选), 如 db,redis,metrics; 默认空 = 不开;
//	                              含未知项时返回错误; 未配端点时一律不开 (见 instrument.go)
//
// service.version 不走环境变量, 由构建时写入 (见 serviceVersion)。
//
// 采样: 全采样 (SDK 默认 ParentBased(AlwaysSample))。当前流量规模下成本可忽略,
// 而验证链路完整性需要每条 trace 都在。
func Init(ctx context.Context) (func(context.Context) error, error) {
	endpoint := os.Getenv(endpointEnv)
	serviceName := os.Getenv(serviceNameEnv)

	// 额外埋点名单写错 = 部署事故, 有没有配端点都拒绝启动 (见 parseInstrumentations)。
	instrumentations, err := parseInstrumentations(os.Getenv(instrumentEnv))
	if err != nil {
		return nil, err
	}

	// ---- 未配置 endpoint: 纯 stdout, 不上报 ----
	version := resolvedServiceVersion()

	if endpoint == "" {
		setInstrumentations(instrumentationSet{}) // 没处送, 额外埋点一律不开
		slog.SetDefault(slog.New(newLogHandler(logLevel, nil)))
		slog.Info("OTel 未启用 (追踪与日志上报均关闭)", "reason", endpointEnv+" 未设置", "service_version", version)
		return func(context.Context) error { return nil }, nil
	}

	// resource 描述"谁在产生这些信号"。WithService 生成本进程的 service.instance.id
	// (随机 UUID, 语义约定里服务实例的身份: 同一服务的各个副本靠它区分);
	// service.version 来自构建时写入的版本号; WithFromEnv 读取 OTEL_SERVICE_NAME 与
	// OTEL_RESOURCE_ATTRIBUTES (排在后面, 运维在环境变量里显式写的值优先);
	// WithTelemetrySDK 补上 SDK 名称与版本。
	//
	// ⚠️ 只构造一次, 追踪、日志、指标共用 —— service.name 不一致会让平台侧把同一个
	// 服务认成两个实体, trace ↔ log 关联直接失效。
	//
	// 注: 追踪与日志的 pod / namespace / node 等 K8s 属性由 Collector 的 k8sattributes
	// processor 按 Pod IP 补齐; 指标那条管道不补, 部署清单可经 OTEL_RESOURCE_ATTRIBUTES
	// 写入 (如 k8s.pod.name)。
	res, err := resource.New(ctx,
		resource.WithService(),
		resource.WithAttributes(semconv.ServiceVersion(version)),
		resource.WithFromEnv(),
		resource.WithTelemetrySDK(),
	)
	if err != nil {
		return nil, fmt.Errorf("构造 OTel resource 失败: %w", err)
	}

	tracerProvider, err := newTracerProvider(ctx, res)
	if err != nil {
		return nil, err
	}

	loggerProvider, err := newLoggerProvider(ctx, res)
	if err != nil {
		// 追踪已装配好, 这里失败要把它关掉再返回, 否则泄漏一个后台导出协程
		_ = tracerProvider.Shutdown(ctx)
		return nil, err
	}

	// 指标只在名单含 metrics 时装配; 不装时全局 MeterProvider 保持 no-op,
	// 连接池指标等的回调不会被调用, 零开销。
	var meterProvider *sdkmetric.MeterProvider
	if instrumentations[InstrumentMetrics] {
		meterProvider, err = newMeterProvider(ctx, res)
		if err != nil {
			_ = errors.Join(loggerProvider.Shutdown(ctx), tracerProvider.Shutdown(ctx))
			return nil, err
		}
	}

	// scope 名用服务名: 平台侧按 ScopeName 做 facet, 一个服务一个 scope 最干净。
	slog.SetDefault(slog.New(newLogHandler(
		logLevel,
		newOTLPHandler(scopeName(serviceName), loggerProvider),
	)))

	setInstrumentations(instrumentations)

	slog.Info("OTel 已启用 (追踪 + 日志)",
		"endpoint", endpoint,
		"service_name", serviceName,
		"service_version", version,
		"instrument", instrumentations.names(),
	)

	return func(ctx context.Context) error {
		// 日志先关: 关停过程本身可能产生日志, 先 flush 掉它们; 再导出最后一轮指标, 最后停追踪。
		// errors.Join 保证一个失败不掩盖另一个。
		logErr := loggerProvider.Shutdown(ctx)
		var meterErr error
		if meterProvider != nil {
			meterErr = meterProvider.Shutdown(ctx)
		}
		return errors.Join(logErr, meterErr, tracerProvider.Shutdown(ctx))
	}, nil
}

// scopeName 决定日志的 ScopeName 列 (平台侧按它做 facet)。
//
// 未配 OTEL_SERVICE_NAME 时退回包路径 —— 至少能看出是 geass-v3 产生的,
// 而不是留一个空字符串让平台侧的 facet 出现无名分组。
func scopeName(serviceName string) string {
	if serviceName == "" {
		return "github.com/bukahou/geass"
	}
	return serviceName
}
