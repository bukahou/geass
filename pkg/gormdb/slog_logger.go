package gormdb

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// slogLogger 把 GORM 的日志接到 slog 默认 logger (pkg/otel.Init 装配的那个):
// 与服务自己的日志同一条通道 —— 进采集端、带 TraceId (从 ctx 取当前 span)。
//
// 级别: 语句出错与慢查询记 WARN (出错多数由调用方处理成 404 / 409 等, 是否需要人介入由调用方判断);
// 「没查到」是业务正常结果, 不记; 其余语句只在 Info 级别时以 DEBUG 记。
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
		slog.WarnContext(ctx, "数据库语句出错", "err", err, "elapsed_ms", elapsed.Milliseconds(), "rows", rows, "sql", sql)
	case l.slowThreshold > 0 && elapsed > l.slowThreshold && l.level >= logger.Warn:
		sql, rows := fc()
		slog.WarnContext(ctx, "数据库慢查询", "elapsed_ms", elapsed.Milliseconds(), "threshold_ms", l.slowThreshold.Milliseconds(), "rows", rows, "sql", sql)
	case l.level >= logger.Info:
		sql, rows := fc()
		slog.DebugContext(ctx, "数据库语句", "elapsed_ms", elapsed.Milliseconds(), "rows", rows, "sql", sql)
	}
}
