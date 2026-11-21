package retention

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 每个任务拿到的 cutoff = now - 自己的保留期。
func TestSweepOnce_各任务按自己的保留期算cutoff(t *testing.T) {
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	got := map[string]time.Time{}
	var mu sync.Mutex
	job := func(name string, keep time.Duration) Job {
		return Job{Name: name, Keep: keep, Purge: func(_ context.Context, cutoff time.Time) (int64, error) {
			mu.Lock()
			defer mu.Unlock()
			got[name] = cutoff
			return 0, nil
		}}
	}
	s := &Sweeper{jobs: []Job{job("a", 30*24*time.Hour), job("b", 180*24*time.Hour)}, runTimeout: time.Minute, now: func() time.Time { return now }}
	s.sweepOnce(context.Background())
	if !got["a"].Equal(now.Add(-30*24*time.Hour)) || !got["b"].Equal(now.Add(-180*24*time.Hour)) {
		t.Fatalf("cutoff 不对: %v", got)
	}
}

// 一个任务 panic、一个任务出错, 其余任务照常跑 —— 看守不能让一个坏任务拖垮整轮。
func TestSweepOnce_坏任务不影响其余(t *testing.T) {
	var ran atomic.Int32
	s := &Sweeper{jobs: []Job{
		{Name: "panic", Keep: time.Hour, Purge: func(context.Context, time.Time) (int64, error) { panic("炸了") }},
		{Name: "err", Keep: time.Hour, Purge: func(context.Context, time.Time) (int64, error) { return 3, errors.New("数据库断了") }},
		{Name: "ok", Keep: time.Hour, Purge: func(context.Context, time.Time) (int64, error) { ran.Add(1); return 7, nil }},
	}, runTimeout: time.Minute, now: time.Now}
	s.sweepOnce(context.Background())
	if ran.Load() != 1 {
		t.Fatal("前面的任务 panic / 出错后, 后面的任务没有跑")
	}
}

// Run 反复跑直到 ctx 结束, 结束后不再跑。
func TestRun_按间隔反复跑且随ctx停止(t *testing.T) {
	var runs atomic.Int32
	s := &Sweeper{jobs: []Job{{Name: "count", Keep: time.Hour, Purge: func(context.Context, time.Time) (int64, error) {
		runs.Add(1)
		return 0, nil
	}}}, interval: 5 * time.Millisecond, runTimeout: time.Second, now: time.Now}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for runs.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("2 秒内只跑了 %d 轮", runs.Load())
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("ctx 结束后 Run 没有返回")
	}
	after := runs.Load()
	time.Sleep(20 * time.Millisecond)
	if runs.Load() != after {
		t.Fatal("Run 返回后仍在跑")
	}
}

func TestNewSweeper_配置校验(t *testing.T) {
	ok := Job{Name: "x", Keep: time.Hour, Purge: func(context.Context, time.Time) (int64, error) { return 0, nil }}
	if _, err := NewSweeper(30*time.Second, ok); err == nil {
		t.Fatal("间隔短于 1 分钟应拒绝")
	}
	if _, err := NewSweeper(time.Hour, Job{Name: "缺函数", Keep: time.Hour}); err == nil {
		t.Fatal("缺清理函数应拒绝")
	}
	if _, err := NewSweeper(time.Hour, Job{Name: "缺保留期", Purge: ok.Purge}); err == nil {
		t.Fatal("缺保留期应拒绝")
	}
	if _, err := NewSweeper(time.Hour, ok); err != nil {
		t.Fatalf("合法配置被拒: %v", err)
	}
}
