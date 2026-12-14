package otel

import (
	"context"
	"log/slog"

	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
)

// sourceLevel 是两条通路【共同】的「带源码位置」门槛: WARN 及以上带, INFO / DEBUG 不带。
//
// INFO / DEBUG 量大且多是流程记录, 位置价值低; WARN 以上是要回到代码里看的。
// 与 logLevel 同理, 只在这一处定义 —— 两路各定一个, 迟早一路带一路不带。
const sourceLevel = slog.LevelWarn

// sourceSplitHandler 按级别把记录交给两个只差「带不带源码位置」的 handler。
//
// 为什么要两个: slog 的 AddSource 与 otelslog 的 WithSource 都是整个 handler 的开关,
// 不分级别。两条通路都用它来切, 门槛就只有 sourceLevel 一处。
//
// 记录的 PC 为 0 (位置未知, 如封装找不到业务调用方) 时走不带位置的那个:
// 两路都不写位置, 不写空串冒充。
type sourceSplitHandler struct {
	plain   slog.Handler // 不带位置
	located slog.Handler // 带位置
}

func splitBySourceLevel(plain, located slog.Handler) slog.Handler {
	return &sourceSplitHandler{plain: plain, located: located}
}

func (h *sourceSplitHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if level >= sourceLevel {
		return h.located.Enabled(ctx, level)
	}
	return h.plain.Enabled(ctx, level)
}

func (h *sourceSplitHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= sourceLevel && r.PC != 0 {
		return h.located.Handle(ctx, r)
	}
	return h.plain.Handle(ctx, r)
}

// WithAttrs / WithGroup 两边都要转发, 否则 With 的属性只出现在一部分级别的日志里。
func (h *sourceSplitHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &sourceSplitHandler{plain: h.plain.WithAttrs(attrs), located: h.located.WithAttrs(attrs)}
}

func (h *sourceSplitHandler) WithGroup(name string) slog.Handler {
	return &sourceSplitHandler{plain: h.plain.WithGroup(name), located: h.located.WithGroup(name)}
}

// sourceAsCodeAttrs 是 stdout JSON handler 的 ReplaceAttr: 把 slog 自带的
// "source":{function,file,line} 换成顶层的 code.file.path / code.line.number / code.function.name ——
// 与 otelslog 的 WithSource 输出同名同值 (semconv v1.43.0), 两路查位置用同一套字段。
//
// 其余属性原样返回 (time / level / msg 的格式是平台侧契约, 不动)。
func sourceAsCodeAttrs(groups []string, a slog.Attr) slog.Attr {
	if len(groups) != 0 || a.Key != slog.SourceKey {
		return a
	}
	src, ok := a.Value.Any().(*slog.Source)
	if !ok {
		return a
	}
	if src.File == "" {
		return slog.Attr{} // 位置未知: 不写
	}
	// 空 key 的 group 会被内联到当前层 (slog 的约定), 即三个字段落在顶层
	return slog.Group("",
		slog.String(string(semconv.CodeFilePathKey), src.File),
		slog.Int(string(semconv.CodeLineNumberKey), src.Line),
		slog.String(string(semconv.CodeFunctionNameKey), src.Function),
	)
}
