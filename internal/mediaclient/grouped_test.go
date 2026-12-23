package mediaclient

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"testing"
)

type recordingClient struct {
	mu    sync.Mutex
	calls map[string][]int64
	fail  string
}

func (c *recordingClient) BatchGetByType(_ context.Context, mt string, ids []int64) (map[int64]*MediaInfo, error) {
	c.mu.Lock()
	c.calls[mt] = append([]int64(nil), ids...)
	c.mu.Unlock()
	if mt == c.fail {
		return nil, errors.New("下游挂了")
	}
	out := map[int64]*MediaInfo{}
	for _, id := range ids {
		out[id] = &MediaInfo{ID: id, MediaType: mt}
	}
	return out, nil
}

type warnCount struct{ n int }

func (w *warnCount) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }
func (w *warnCount) Handle(context.Context, slog.Record) error    { w.n++; return nil }
func (w *warnCount) WithAttrs([]slog.Attr) slog.Handler           { return w }
func (w *warnCount) WithGroup(string) slog.Handler                { return w }

// 每类一次调用且同类去重; 某一类失败时只缺这一类并记一条 WARN, 其余照常。
func TestBatchGetGrouped(t *testing.T) {
	rec := &warnCount{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })

	c := &recordingClient{calls: map[string][]int64{}, fail: "av"}
	refs := []MediaRef{{"anime", 1}, {"anime", 2}, {"anime", 1}, {"drama", 7}, {"av", 9}}
	got := BatchGetGrouped(context.Background(), c, refs, "test")

	ids := c.calls["anime"]
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(c.calls) != 3 || len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("应每类一次调用且同类去重, 实际 %v", c.calls)
	}
	for _, w := range []struct {
		ref          MediaRef
		info, failed bool
	}{{MediaRef{"anime", 2}, true, false}, {MediaRef{"drama", 7}, true, false}, {MediaRef{"anime", 99}, false, false}, {MediaRef{"av", 9}, false, true}} {
		if info, failed := got.Find(w.ref.MediaType, w.ref.MediaID); (info != nil) != w.info || failed != w.failed {
			t.Errorf("%v: 应为 有信息=%v 没取到=%v, 实际 %v / %v", w.ref, w.info, w.failed, info != nil, failed)
		}
	}
	if rec.n != 1 {
		t.Fatalf("失败的那一类应记一条 WARN, 实际 %d", rec.n)
	}
}
