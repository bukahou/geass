// Package retention 定期清理 user 服务里只增不减的表 (登录失败计数、验证码、失效会话、登录历史)。
//
// 跑在 user 进程里而不是外部定时任务: 三套部署 (家里集群的 dev / prod、VM 上的 compose) 都能跑,
// 不需要各自再配一套。多个副本同时清同一批行是无害的 —— 删除是幂等的。
package retention

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"
)

// Job 是一类要清理的数据: 早于 now-Keep 的行由 Purge 删除。
type Job struct {
	Name  string
	Keep  time.Duration
	Purge func(ctx context.Context, cutoff time.Time) (int64, error)
}

// Sweeper 按固定间隔把所有 Job 跑一遍。
type Sweeper struct {
	jobs       []Job
	interval   time.Duration
	runTimeout time.Duration
	// firstDelay 首轮之前随机等待的上限: 多副本同时启动时错开, 也不和启动抢数据库。
	firstDelay time.Duration
	now        func() time.Time
}

// NewSweeper 构造清理器。interval 是两轮之间的间隔; 每一轮整体受 interval 的一半约束。
func NewSweeper(interval time.Duration, jobs ...Job) (*Sweeper, error) {
	if interval < time.Minute {
		return nil, fmt.Errorf("清理间隔 %s 太短 (至少 1 分钟)", interval)
	}
	for _, j := range jobs {
		if j.Purge == nil || j.Keep <= 0 {
			return nil, fmt.Errorf("清理任务 %q 缺少清理函数或保留期", j.Name)
		}
	}
	return &Sweeper{
		jobs: jobs, interval: interval, runTimeout: interval / 2,
		firstDelay: 5 * time.Minute, now: time.Now,
	}, nil
}

// Run 阻塞到 ctx 结束。每一轮里某个任务失败或 panic 不影响其余任务, 也不让循环退出。
func (s *Sweeper) Run(ctx context.Context) {
	wait := time.Duration(0)
	if s.firstDelay > 0 {
		wait = rand.N(s.firstDelay)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s.sweepOnce(ctx)
		timer.Reset(s.interval)
	}
}

// sweepOnce 把每个任务跑一遍。
func (s *Sweeper) sweepOnce(ctx context.Context) {
	runCtx, cancel := context.WithTimeout(ctx, s.runTimeout)
	defer cancel()
	now := s.now()
	for _, j := range s.jobs {
		s.runJob(runCtx, j, now.Add(-j.Keep))
	}
}

func (s *Sweeper) runJob(ctx context.Context, j Job, cutoff time.Time) {
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "定期清理的任务崩溃, 本轮跳过它, 下一轮照常",
				"event", "retention.panic", "job", j.Name, "panic", fmt.Sprint(p))
		}
	}()
	n, err := j.Purge(ctx, cutoff)
	if err != nil {
		slog.WarnContext(ctx, "定期清理失败, 下一轮重试",
			"event", "retention.failed", "job", j.Name, "deleted", n, "err", err)
		return
	}
	if n > 0 {
		slog.InfoContext(ctx, "定期清理完成",
			"event", "retention.purged", "job", j.Name, "deleted", n, "cutoff", cutoff.UTC().Format(time.RFC3339))
	}
}
