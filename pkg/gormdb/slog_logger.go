package gormdb

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils"
)

// slogLogger 把 GORM 的日志接到 slog 默认 logger (pkg/otel.Init 装配的那个):
// 与服务自己的日志同一条通道 —— 进采集端、带 TraceId (从 ctx 取当前 span)。
//
// 级别: 语句出错与慢查询记 WARN (出错多数由调用方处理成 404 / 409 等, 是否需要人介入由调用方判断);
// 「没查到」是业务正常结果, 不记; 请求已取消 (调用方断开) 时语句出错只记 DEBUG;
// 其余语句只在 Info 级别时以 DEBUG 记。
//
// 两条 WARN 的源码位置记成【业务调用方】(发起这条语句的 repository 那一行), 不是本文件 ——
// 公共封装记的日志要由封装带上调用方的位置, 否则所有数据库 WARN 都指向同一行。
type slogLogger struct {
	level         logger.LogLevel
	slowThreshold time.Duration
}

func newSlogLogger(level logger.LogLevel, slow time.Duration) logger.Interface {
	return slogLogger{level: level, slowThreshold: slow}
}

func (l slogLogger) LogMode(level logger.LogLevel) logger.Interface {
	l.level = level
	return l
}

// ParamsFilter 实现 gorm.ParamsFilter: 交给 Trace 的语句只留占位符, 不代入参数值。
//
// 参数里有用户输入 (邮箱、搜索词……), 而这里的日志进采集端, 看日志的人与 AI 都读得到。
// GORM 拼日志语句前会先问 logger 有没有这个方法 (官方 logger 的 ParameterizedQueries 同此做法);
// 返回空参数后, 语句里的 ? 原样保留。三条日志 (出错 / 慢查询 / DEBUG 语句) 都经这里。
func (slogLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

func (l slogLogger) Info(ctx context.Context, msg string, args ...any) {
	if l.level >= logger.Info {
		slog.InfoContext(ctx, "数据库: "+fmt.Sprintf(msg, args...))
	}
}

func (l slogLogger) Warn(ctx context.Context, msg string, args ...any) {
	if l.level >= logger.Warn {
		slog.WarnContext(ctx, "数据库: "+fmt.Sprintf(msg, args...))
	}
}

func (l slogLogger) Error(ctx context.Context, msg string, args ...any) {
	if l.level >= logger.Error {
		slog.WarnContext(ctx, "数据库: "+fmt.Sprintf(msg, args...))
	}
}

func (l slogLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if l.level <= logger.Silent {
		return
	}
	elapsed := time.Since(begin)
	switch {
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && l.level >= logger.Error:
		sql, rows := fc()
		// 调用方已断开: 驱动关掉连接后报的「连接已关闭」不是数据库的问题。看 ctx, 不看 err。
		if errors.Is(ctx.Err(), context.Canceled) {
			slog.DebugContext(ctx, "数据库语句因请求取消而中断", "err", err, "elapsed_ms", elapsed.Milliseconds(), "sql", sql)
			return
		}
		// ⚠️ CallerFrame 必须在 Trace 里直接调: 它跳过固定的 3 层 (runtime.Callers / CallerFrame /
		// 它的调用方) 再找第一个不在 GORM 源码里的帧。经 utils.FileWithLineNum 或本包的辅助函数
		// 多套一层, 找到的就是本文件自己。
		logAtCaller(ctx, slog.LevelWarn, utils.CallerFrame(), "数据库语句出错",
			"err", err, "elapsed_ms", elapsed.Milliseconds(), "rows", rows, "sql", sql)
	case l.slowThreshold > 0 && elapsed > l.slowThreshold && l.level >= logger.Warn:
		sql, rows := fc()
		logAtCaller(ctx, slog.LevelWarn, utils.CallerFrame(), "数据库慢查询",
			"elapsed_ms", elapsed.Milliseconds(), "threshold_ms", l.slowThreshold.Milliseconds(), "rows", rows, "sql", sql)
	case l.level >= logger.Info:
		sql, rows := fc()
		slog.DebugContext(ctx, "数据库语句", "elapsed_ms", elapsed.Milliseconds(), "rows", rows, "sql", sql)
	}
}

// logAtCaller 以 caller 为源码位置记一条日志 (slog 给封装函数的标准做法: 自己构造带 PC 的记录)。
//
// caller 找不到 (PC 为 0) 时记录不带位置 —— 不拿本文件的位置冒充。
func logAtCaller(ctx context.Context, level slog.Level, caller runtime.Frame, msg string, args ...any) {
	h := slog.Default().Handler()
	if !h.Enabled(ctx, level) {
		return
	}
	var pc uintptr
	if caller.PC != 0 {
		// Frame.PC 是调用指令的地址; 记录里要的是 runtime.Callers 给的那种返回地址 (解析时会减 1)
		pc = caller.PC + 1
	}
	r := slog.NewRecord(time.Now(), level, msg, pc)
	r.Add(args...)
	_ = h.Handle(ctx, r)
}
