package otel

import (
	"context"
	"log/slog"
	"slices"

	"go.opentelemetry.io/otel/trace"
)

// stdout 上关联链路的字段名 —— OTel「非 OTLP 日志格式中的 trace context」约定的名字。
// OTLP 通路不需要: otelslog 从 ctx 取 span, 写进记录本身的 TraceId / SpanId。
const (
	traceIDKey = "trace_id"
	spanIDKey  = "span_id"
)

// traceContextHandler 给 stdout 通路的记录补 trace_id / span_id (ctx 里有有效 span 时)。
//
// # 为什么要记住 With / WithGroup 的顺序
//
// 直接往记录上加属性, 在 logger.WithGroup("db") 之后会落进 "db" 组里 ——
// kubectl logs | jq '.trace_id' 就取不到了。所以开过 group 时, 在开 group 之前的
// 那一层挂上这两个字段, 再按原顺序重放 With / WithGroup。没开过 group (绝大多数情况)
// 时直接加在记录上, 不付这份开销。
type traceContextHandler struct {
	base  slog.Handler                      // 还没开任何 group 的那一层 (之前 With 的属性已挂上)
	inner slog.Handler                      // base 之上依次套过 steps 的结果, 平时就用它
	steps []func(slog.Handler) slog.Handler // base → inner 之间的 WithGroup / WithAttrs, 按调用顺序
}

func withTraceContext(h slog.Handler) slog.Handler {
	return &traceContextHandler{base: h, inner: h}
}

func (h *traceContextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *traceContextHandler) Handle(ctx context.Context, r slog.Record) error {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return h.inner.Handle(ctx, r)
	}
	ids := []slog.Attr{
		slog.String(traceIDKey, sc.TraceID().String()),
		slog.String(spanIDKey, sc.SpanID().String()),
	}
	if len(h.steps) == 0 {
		r = r.Clone() // 记录可能被别的通路共享, 改之前先拷
		r.AddAttrs(ids...)
		return h.inner.Handle(ctx, r)
	}
	located := h.base.WithAttrs(ids)
	for _, step := range h.steps {
		located = step(located)
	}
	return located.Handle(ctx, r)
}

func (h *traceContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	if len(h.steps) == 0 {
		next := h.base.WithAttrs(attrs)
		return &traceContextHandler{base: next, inner: next}
	}
	return &traceContextHandler{
		base:  h.base,
		inner: h.inner.WithAttrs(attrs),
		// Clip: 从同一个父 handler 派生的兄弟各自追加, 不共用底层数组
		steps: append(slices.Clip(h.steps), func(x slog.Handler) slog.Handler { return x.WithAttrs(attrs) }),
	}
}

func (h *traceContextHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h // slog 约定: 空组名等于没开组
	}
	return &traceContextHandler{
		base:  h.base,
		inner: h.inner.WithGroup(name),
		steps: append(slices.Clip(h.steps), func(x slog.Handler) slog.Handler { return x.WithGroup(name) }),
	}
}
