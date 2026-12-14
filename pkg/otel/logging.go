package otel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
)

// logLevelEnv 控制应用日志级别。
//
// 不复用 OTEL_LOG_LEVEL: 那个变量在 OTel 规范里指 SDK 【自身】的诊断日志级别,
// 跟应用日志是两回事, 混用会让"调低 SDK 噪声"和"打开业务 DEBUG"互相干扰。
const logLevelEnv = "GEASS_LOG_LEVEL"

// logLevel 是两条输出通路【共同】的级别门槛。
//
// 为什么两侧必须一致: fanoutHandler.Enabled 取子 handler 的 OR, 若 stdout 卡在
// INFO 而 OTLP 放行 DEBUG, DEBUG 日志就会"只进 ClickHouse 不进 kubectl logs" ——
// 一个查问题时极难想到的隐藏通道。统一门槛让两处所见永远相同。
//
// 默认 INFO; 排障时把 GEASS_LOG_LEVEL 设成 debug 即可放开 (无需改代码重新发版)。
var logLevel = resolveLogLevel(os.Getenv(logLevelEnv))

// resolveLogLevel 解析级别名, 无法识别时退回 INFO。
//
// 刻意不报错: 日志级别配错不该让服务起不来 —— 与 pkg/otel 整体"可观测性
// 降级不影响业务"的原则一致。
func resolveLogLevel(raw string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// stdoutWriter 是 stdout 通路的输出 (测试时换成内存缓冲)。
var stdoutWriter io.Writer = os.Stdout

// newStdoutHandler 构造写 stdout 的 JSON handler (保留 kubectl logs 能力)。
//
// time 保持 slog 默认的 RFC3339Nano, level 保持大写 INFO/WARN/ERROR/DEBUG ——
// 后者正是平台侧契约要求的 SeverityText 取值, 改写会被平台自检当作格式漂移报 ERROR。
// ReplaceAttr 只改 source 一项 (换成 code.* 三个字段, 见 sourceAsCodeAttrs)。
//
// 外面两层: WARN 及以上带源码位置 (splitBySourceLevel, 与 OTLP 通路同一门槛);
// 有 span 时补 trace_id / span_id (withTraceContext)。
func newStdoutHandler(level slog.Level) slog.Handler {
	w := &syncWriter{w: stdoutWriter} // 两个 JSON handler 共用一个输出, 一行一次写完
	return withTraceContext(splitBySourceLevel(
		slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}),
		slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, AddSource: true, ReplaceAttr: sourceAsCodeAttrs}),
	))
}

// syncWriter 让共用一个输出的多个 handler 每次整段写入, 行与行不交错。
type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// newOTLPHandler 构造把日志送往 OTLP 的 slog handler。
//
// scope 决定 ClickHouse 的 ScopeName 列 (平台侧按它做 facet)。
// WARN 及以上带源码位置 (code.file.path / code.line.number / code.function.name),
// 与 stdout 通路同一门槛 (splitBySourceLevel)。TraceId / SpanId 由 otelslog 从 ctx 取。
func newOTLPHandler(scope string, provider *sdklog.LoggerProvider) slog.Handler {
	return splitBySourceLevel(
		otelslog.NewHandler(scope, otelslog.WithLoggerProvider(provider), otelslog.WithSource(false)),
		otelslog.NewHandler(scope, otelslog.WithLoggerProvider(provider), otelslog.WithSource(true)),
	)
}

// ============ 级别门槛 ============

// levelHandler 给一个不认级别的 handler 套上门槛。
//
// # 为什么需要它
//
// otelslog 的 handler 【没有】级别概念 —— 它的 Enabled 对任何级别都返回 true。
// 而 fanoutHandler.Enabled 取子 handler 的 OR, 于是:
//
//	DEBUG → stdout 说不要 → OTLP 说要 → OR 通过 → Handle 里 stdout 被跳过
//	     → 结果: DEBUG 只进 ClickHouse, 不进 kubectl logs
//
// 那正是本文件顶部注释一直警告的"隐藏通道"。⚠️ 它曾经真实存在于生产:
// 2026-09-04 实测 login.denied 在 ClickHouse 34 条 / kubectl logs 0 条。
// 注释预言了它, 但实现没有兑现 —— 所以现在把门槛做成【结构】而不是叮嘱。
type levelHandler struct {
	level slog.Level
	inner slog.Handler
}

// withLevel 包一层门槛。
func withLevel(level slog.Level, inner slog.Handler) slog.Handler {
	return &levelHandler{level: level, inner: inner}
}

// Enabled 取【与】而不是或: 我们的门槛与内层的门槛都要满足。
//
// ⚠️ ⛔ 不得写成只问 inner —— 那样就退回成"内层说了算", 即本类型要修的那个缺陷。
// 用【与】而不是直接忽略 inner, 是为了万一内层将来有了自己的门槛时不会被我们放宽。
func (h *levelHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level && h.inner.Enabled(ctx, level)
}

func (h *levelHandler) Handle(ctx context.Context, r slog.Record) error {
	return h.inner.Handle(ctx, r)
}

func (h *levelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &levelHandler{level: h.level, inner: h.inner.WithAttrs(attrs)}
}

func (h *levelHandler) WithGroup(name string) slog.Handler {
	return &levelHandler{level: h.level, inner: h.inner.WithGroup(name)}
}

// newLogHandler 按【同一个】门槛装配应用日志的两条通路。
//
// ⭐ level 在签名里只出现一次, 这是刻意的:
// 「两条通路门槛不一致」因此成为一个【构造不出来】的状态, 而不是一条
// 需要后人记得遵守的注释。能用类型表达的约束不该留给纪律。
//
// otlp 为 nil 表示未配置上报端点 —— 此时只有 stdout 一条路。
func newLogHandler(level slog.Level, otlp slog.Handler) slog.Handler {
	stdout := newStdoutHandler(level)
	if otlp == nil {
		return stdout
	}
	return newFanoutHandler(stdout, withLevel(level, otlp))
}

// newLoggerProvider 装配 LoggerProvider (OTLP gRPC + 批量导出)。
//
// 与 TracerProvider 共用调用方传入的 resource —— service.name 一致是
// 平台侧做 trace ↔ log 关联的前提。
//
// 注意本 provider 【不设为全局】: 日志的出口是 slog 默认 logger, 由 Init 装配;
// 设全局 LoggerProvider 会给"还有另一条日志通路"的错觉。
func newLoggerProvider(ctx context.Context, res *resource.Resource) (*sdklog.LoggerProvider, error) {
	exporter, err := otlploggrpc.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("创建 OTLP log exporter 失败: %w", err)
	}

	return sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
		sdklog.WithResource(res),
	), nil
}

// ============ fan-out handler ============

// fanoutHandler 把每条日志同时投递给多个 slog.Handler。
//
// 存在理由: 标准库没有"一条日志写两处"的 handler, 而本项目需要
// stdout (kubectl logs, 排障第一现场) 与 OTLP (平台聚合查询) 两条通路并存。
// 40 行的事, 不值得引第三方 multi-handler 库。
type fanoutHandler struct {
	handlers []slog.Handler
}

func newFanoutHandler(handlers ...slog.Handler) slog.Handler {
	return &fanoutHandler{handlers: handlers}
}

// Enabled 只要有一个子 handler 接收就返回 true (否则该级别日志会被整体丢弃)。
func (h *fanoutHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, sub := range h.handlers {
		if sub.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

// Handle 逐个转发。单个子 handler 失败不影响其余 —— 例如 OTLP 侧出错时,
// stdout 那条仍要写出去 (排障时它比上报更重要)。
func (h *fanoutHandler) Handle(ctx context.Context, record slog.Record) error {
	var errs []error
	for _, sub := range h.handlers {
		if !sub.Enabled(ctx, record.Level) {
			continue
		}
		// 传副本: slog.Record 含内部状态, 多个 handler 共享同一份会相互干扰
		if err := sub.Handle(ctx, record.Clone()); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// WithAttrs 必须对【每个】子 handler 各调一次再组回新的 fanout。
//
// ⚠️ 这是本类型最容易写错的地方: 只对其中一个调用 (或调用后不重新组装),
// 会导致 logger.With(...) 挂上的属性只出现在一条通路里 —— 而两条通路平时
// 看起来都正常, 只有在比对 stdout 与 ClickHouse 时才会发现字段对不上。
// 见 logging_test.go 的 TestFanoutWithAttrs。
func (h *fanoutHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := make([]slog.Handler, len(h.handlers))
	for i, sub := range h.handlers {
		next[i] = sub.WithAttrs(attrs)
	}
	return &fanoutHandler{handlers: next}
}

// WithGroup 同 WithAttrs, 必须逐个转发。
func (h *fanoutHandler) WithGroup(name string) slog.Handler {
	next := make([]slog.Handler, len(h.handlers))
	for i, sub := range h.handlers {
		next[i] = sub.WithGroup(name)
	}
	return &fanoutHandler{handlers: next}
}
