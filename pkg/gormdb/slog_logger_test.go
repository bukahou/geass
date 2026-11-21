package gormdb

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type levelCounter struct{ warn, other int }

func (c *levelCounter) Enabled(context.Context, slog.Level) bool { return true }
func (c *levelCounter) Handle(_ context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		c.warn++
	} else {
		c.other++
	}
	return nil
}
func (c *levelCounter) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *levelCounter) WithGroup(string) slog.Handler      { return c }

// GORM 的语句出错与慢查询经 slog 记 WARN; 「没查到」与正常的快语句在 Warn 级别下不记。
func TestSlogLogger_级别(t *testing.T) {
	rec := &levelCounter{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })

	l := newSlogLogger(logger.Warn, time.Second)
	sql := func() (string, int64) { return "SELECT 1", 1 }
	ctx := context.Background()

	l.Trace(ctx, time.Now(), sql, errors.New("连接断开"))
	l.Trace(ctx, time.Now().Add(-2*time.Second), sql, nil)
	if rec.warn != 2 {
		t.Fatalf("出错与慢查询应各记一条 WARN, 实际 warn=%d other=%d", rec.warn, rec.other)
	}
	l.Trace(ctx, time.Now(), sql, gorm.ErrRecordNotFound)
	l.Trace(ctx, time.Now(), sql, nil)
	if rec.warn != 2 || rec.other != 0 {
		t.Fatalf("没查到与快语句不该记, 实际 warn=%d other=%d", rec.warn, rec.other)
	}
	l.LogMode(logger.Silent).Trace(ctx, time.Now(), sql, errors.New("x"))
	if rec.warn != 2 {
		t.Fatal("Silent 级别不该记任何东西")
	}
}
