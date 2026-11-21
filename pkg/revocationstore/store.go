// Package revocationstore 装配吊销纪元存储 (localauth.RevocationStore), 是 user 与 gateway
// 两侧的唯一装配入口 —— 两侧必须选到同一个 Redis 与同一个 key 前缀, 所以只写一处。
//
// # Redis 是可选的
//
//	没配置        → 返回 nil; localauth 视为未启用, 只靠 access TTL 兜底
//	配置写错      → error, 调用方拒绝启动 (这不会自愈)
//	配了但连不上  → 返回一个在后台反复重连的存储, 服务照常启动;
//	                连上前每次读写都报 ErrUnavailable: 读侧由 localauth 放行并发
//	                session.revocation_check_unavailable 事件, 写侧由调用方记 WARN 后继续
//
// 连不上期间, 改密、封禁、登出对已签发 access token 的「立即生效」退回为「最长一个
// access TTL 后生效」—— 与不配 Redis 时相同。会话本身的吊销不依赖 Redis, 不受影响。
package revocationstore

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/bukahou/gokit/localauth"
	"github.com/bukahou/gokit/localauth/redisstore"

	"github.com/bukahou/geass/pkg/redistarget"
)

// ErrUnavailable 表示存储尚未连上 Redis。
var ErrUnavailable = errors.New("吊销纪元存储暂不可用: Redis 尚未连上")

// 重连间隔: 从 initialRetry 起每次翻倍, 封顶 maxRetry。
const (
	initialRetry = time.Second
	maxRetry     = time.Minute
)

// builder 构造真正的存储 (连 Redis 并 ping)。测试替换它。
type builder func() (localauth.RevocationStore, error)

// OpenOptional 按目标装配吊销纪元存储。ctx 结束时停止后台重连。
func OpenOptional(
	ctx context.Context, t redistarget.Target, prefix string, ttl time.Duration,
) (localauth.RevocationStore, error) {
	if !t.Enabled() {
		return nil, nil
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	if ttl <= 0 {
		return nil, errors.New("吊销纪元 TTL 必须为正")
	}
	build := func() (localauth.RevocationStore, error) {
		if t.IsSentinel() {
			return redisstore.NewRedisSentinelRevocationStore(t.Master(), t.Addrs(), t.DB, prefix, ttl)
		}
		return redisstore.NewRedisRevocationStore(t.URL, prefix, ttl)
	}
	return openWith(ctx, build, initialRetry, maxRetry, t.Kind), nil
}

// openWith 先同步试一次; 失败则返回重连存储并在后台继续试。
//
// 配置已在调用前校验过, 所以这里的失败一律按「连不上」处理。
func openWith(
	ctx context.Context, build builder, first, ceiling time.Duration, kind string,
) localauth.RevocationStore {
	s, err := build()
	if err == nil {
		return s
	}
	slog.Warn("吊销纪元存储暂时连不上 Redis, 带自动重连继续运行; 连上前改密、封禁、登出对已签发的 access token 要等它过期才生效",
		"kind", kind, "err", err)
	r := &reconnecting{}
	go r.connectLoop(ctx, build, first, ceiling, kind)
	return r
}

// reconnecting 在真正的存储连上之前报 ErrUnavailable, 连上之后原样转发。
type reconnecting struct {
	current atomic.Pointer[storeBox]
}

type storeBox struct{ store localauth.RevocationStore }

func (r *reconnecting) LoadEpoch(ctx context.Context, userID string) (time.Time, bool, error) {
	if b := r.current.Load(); b != nil {
		return b.store.LoadEpoch(ctx, userID)
	}
	return time.Time{}, false, ErrUnavailable
}

func (r *reconnecting) SaveEpoch(ctx context.Context, userID string, epoch time.Time) error {
	if b := r.current.Load(); b != nil {
		return b.store.SaveEpoch(ctx, userID, epoch)
	}
	return ErrUnavailable
}

// connectLoop 按退避间隔重试, 连上即换入并退出。连上之后的断线由 go-redis 自己重连。
func (r *reconnecting) connectLoop(
	ctx context.Context, build builder, first, ceiling time.Duration, kind string,
) {
	wait := first
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s, err := build()
		if err == nil {
			r.current.Store(&storeBox{store: s})
			slog.Info("吊销纪元存储已连上 Redis, 吊销恢复立即生效", "kind", kind)
			return
		}
		wait = min(wait*2, ceiling)
		slog.Warn("吊销纪元存储仍连不上 Redis, 稍后重试", "kind", kind, "retry_in", wait.String(), "err", err)
		timer.Reset(wait)
	}
}
