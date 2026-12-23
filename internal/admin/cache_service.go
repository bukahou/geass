package admin

import (
	"context"
	"log/slog"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/operationlog"
)

// 运维页的缓存部分: 每一份有几条、清掉。

const (
	cachePurgeAction = "cache.purge"
	cacheTarget      = "cache" // admin_operations.target_type; 编号是清的那一份, 见 cacheEverything
	cacheEverything  = "all"
	// cacheStatsLimit 读状态最多等多久: 连不上时页面照样要很快打开。
	cacheStatsLimit = 2 * time.Second
)

// cacheState 缓存服务现在怎么样。
type cacheState int

const (
	cacheOK cacheState = iota
	cacheUnreachable
	cacheOff
)

// CacheGroup 可以单独清的一份缓存。Keys 为 nil = 不知道。
type CacheGroup struct {
	Resource      string // 媒体类型或 tag
	Keys          *int64
	LatestAddedAt *time.Time
}

// CacheReport 运维页的缓存部分。TotalKeys / HitPercent 为 nil = 不知道, ⛔ 不能当成 0。
type CacheReport struct {
	State      cacheState
	Groups     []CacheGroup
	Uncached   []string // 没有缓存的类型
	TotalKeys  *int64
	HitPercent *int32
	TTL        time.Duration
}

// CacheReport 缓存连不上不算失败: 类型与最近入库照样给, 条数留空。
func (s *Service) CacheReport(ctx context.Context) (CacheReport, error) {
	out := CacheReport{TTL: s.cacheTTL}
	latest, err := s.repo.LatestAddedAt(ctx)
	if err != nil {
		return CacheReport{}, err
	}
	stats, state := s.cacheStats(ctx)
	out.State = state
	keysOf := func(resource string) *int64 {
		if state != cacheOK {
			return nil
		}
		n := stats.ByResource[resource]
		return &n
	}
	for _, t := range mediaTables {
		if t.CacheResource == "" {
			out.Uncached = append(out.Uncached, t.Type)
			continue
		}
		out.Groups = append(out.Groups, CacheGroup{Resource: t.Type, Keys: keysOf(t.CacheResource), LatestAddedAt: latest[t.Type]})
	}
	out.Groups = append(out.Groups, CacheGroup{Resource: cache.ResourceTag, Keys: keysOf(cache.ResourceTag)})
	if state == cacheOK {
		out.TotalKeys = &stats.KeyCount
		if reads := stats.Hits + stats.Misses; reads > 0 {
			percent := int32(stats.Hits * 100 / reads)
			out.HitPercent = &percent
		}
	}
	return out, nil
}

func (s *Service) cacheStats(ctx context.Context) (cache.CacheStats, cacheState) {
	provider, ok := s.cache.(cache.StatsProvider)
	if !s.cacheEnabled || !ok {
		return cache.CacheStats{}, cacheOff
	}
	ctx, cancel := context.WithTimeout(ctx, cacheStatsLimit)
	defer cancel()
	stats, err := provider.Stats(ctx, cache.PurgePrefixes("")[0])
	if err != nil {
		slog.WarnContext(ctx, "读不到缓存的状态, 页面上按连不上显示", "err", err)
		return cache.CacheStats{}, cacheUnreachable
	}
	return stats, cacheOK
}

// cachePurged 操作记录里: 清之前有几条、之后几条。
type cachePurged struct {
	Keys int64 `json:"keys"`
}

// PurgeCacheAs 清缓存并记进操作记录。缓存不在数据库里, 只能先清后记; recorded = false 说明清了但没记上。
func (s *Service) PurgeCacheAs(ctx context.Context, actor binuuid.ID, resource string) (deleted int64, recorded bool, err error) {
	deleted, err = s.PurgeMediaCache(ctx, resource)
	if err != nil {
		return deleted, false, err
	}
	target := operationlog.Target{Type: cacheTarget, ID: resource, Before: cachePurged{Keys: deleted}, After: cachePurged{}}
	if resource == "" {
		target.ID = cacheEverything
	}
	if err := operationlog.Append(context.WithoutCancel(ctx), s.repo.db, actor, cachePurgeAction, time.Now(), target); err != nil {
		slog.ErrorContext(ctx, "缓存已清, 但没有记进操作记录", "resource", target.ID, "deleted_keys", deleted, "err", err)
		return deleted, false, nil
	}
	return deleted, true, nil
}
