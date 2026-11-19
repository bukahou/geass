package shared

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"connectrpc.com/connect"
)

type countWarn struct{ n int }

func (c *countWarn) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }
func (c *countWarn) Handle(context.Context, slog.Record) error    { c.n++; return nil }
func (c *countWarn) WithAttrs([]slog.Attr) slog.Handler           { return c }
func (c *countWarn) WithGroup(string) slog.Handler                { return c }

// 下游故障要留 WARN; NotFound 是「没有」的正常结果, 不记 (对照)。
func TestLogDegraded(t *testing.T) {
	rec := &countWarn{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })

	LogDegraded(context.Background(), "x", connect.NewError(connect.CodeUnavailable, errors.New("down")))
	LogDegraded(context.Background(), "x", errors.New("裸错误也算故障"))
	if rec.n != 2 {
		t.Fatalf("故障应各记一条 WARN, 实际 %d", rec.n)
	}
	LogDegraded(context.Background(), "x", connect.NewError(connect.CodeNotFound, errors.New("没有")))
	if rec.n != 2 {
		t.Fatalf("NotFound 不该记 WARN, 实际共 %d", rec.n)
	}
}
