package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/cache"
)

// 输入边界。分析查询都是全表聚合, 参数只影响输出体积, 但仍要夹逼 ——
// pageSize 的教训 (无上限的客户端数字 = 免认证放大器) 同样适用这里。
const (
	defaultRecentLimit = 10
	maxRecentLimit     = 50
	defaultTrendDays   = 30
	maxTrendDays       = 365
	defaultRankLimit   = 20
	maxRankLimit       = 100
)

// ErrCacheUnavailable: 缓存运维操作在 Redis 未接通时的统一错误。
var ErrCacheUnavailable = errors.New("缓存未启用或不可达")

// ErrNoMediaCache: 按类型清缓存时, 该类型没有查询缓存 (注册表里 CacheResource 为空)。
var ErrNoMediaCache = errors.New("该类型没有查询缓存")

// Service 承载分析口径 (转化率怎么算、完播怎么分档) 与参数归一化。
type Service struct {
	repo *Repository
	// cache 指向 media 的 Redis; cacheEnabled=false (没配 Redis) 时为 noop。
	// 区分二者: noop 的 DeleteByPrefix 返回 (0, nil), 若不区分, 清缓存按钮会
	// "成功地删了 0 个 key" —— 静默无效比报错更难排查。
	// 配了但此刻连不上由每次操作的错误体现 (客户端在后台重连, 恢复后无需重启)。
	cache        cache.Cache
	cacheEnabled bool
	// cacheTTL: media 服务的查询缓存存多久
	cacheTTL time.Duration
}

func NewService(repo *Repository, c cache.Cache, cacheEnabled bool, cacheTTL time.Duration) *Service {
	return &Service{repo: repo, cache: c, cacheEnabled: cacheEnabled, cacheTTL: cacheTTL}
}

// ---- 总览 ----

type Dashboard struct {
	MediaStats []TypeStatRow
	Totals     TotalsRow
	Recent     []RecentRow
}

func (s *Service) Dashboard(ctx context.Context, recentLimit int) (Dashboard, error) {
	recentLimit = clamp(recentLimit, defaultRecentLimit, maxRecentLimit)
	stats, err := s.repo.CountByType(ctx)
	if err != nil {
		return Dashboard{}, err
	}
	totals, err := s.repo.CountTotals(ctx)
	if err != nil {
		return Dashboard{}, err
	}
	recent, err := s.repo.ListRecent(ctx, recentLimit)
	if err != nil {
		return Dashboard{}, err
	}
	return Dashboard{MediaStats: stats, Totals: totals, Recent: recent}, nil
}

// ---- 趋势 ----

func (s *Service) WatchTrend(ctx context.Context, days int, mediaType string) ([]TrendRow, error) {
	days = clamp(days, defaultTrendDays, maxTrendDays)
	if mediaType != "" {
		if _, err := lookupMediaTable(mediaType); err != nil {
			return nil, err
		}
	}
	since := time.Now().AddDate(0, 0, -days)
	return s.repo.WatchTrend(ctx, since, mediaType)
}

// ---- 排行 ----

type RankedItem struct {
	RankRow
	// Conversion = favorite/view。口径: view=0 时为 0 而非 NaN/Inf ——
	// "没人看"的转化率没有意义, 但也不该把前端图表炸掉。
	Conversion float64
}

func (s *Service) ContentRanking(ctx context.Context, mediaType, order string, limit int) ([]RankedItem, error) {
	if order == "" {
		order = "view"
	}
	limit = clamp(limit, defaultRankLimit, maxRankLimit)
	rows, err := s.repo.ContentRanking(ctx, mediaType, order, limit)
	if err != nil {
		return nil, err
	}
	out := make([]RankedItem, 0, len(rows))
	for _, r := range rows {
		it := RankedItem{RankRow: r}
		if r.ViewCount > 0 {
			it.Conversion = float64(r.FavoriteCount) / float64(r.ViewCount)
		}
		out = append(out, it)
	}
	return out, nil
}

// ---- 标签热度 / 观看深度 ----

func (s *Service) TagHeat(ctx context.Context, mediaType string) ([]TagHeatRow, error) {
	return s.repo.TagHeat(ctx, mediaType)
}

type WatchDepth struct {
	Coverage    []CoverageRow
	Completion  CompletionRow
	EpisodeDrop []EpisodeDropRow
}

func (s *Service) WatchDepth(ctx context.Context, mediaType string) (WatchDepth, error) {
	if mediaType != "" {
		if _, err := lookupMediaTable(mediaType); err != nil {
			return WatchDepth{}, err
		}
	}
	coverage, err := s.repo.Coverage(ctx)
	if err != nil {
		return WatchDepth{}, err
	}
	completion, err := s.repo.Completion(ctx, mediaType)
	if err != nil {
		return WatchDepth{}, err
	}
	var drop []EpisodeDropRow
	// 分集流失只对 anime 有意义 (其余资源 episode 恒 1)
	if mediaType == "" || mediaType == mediatype.Anime {
		if drop, err = s.repo.EpisodeDrop(ctx); err != nil {
			return WatchDepth{}, err
		}
	}
	return WatchDepth{Coverage: coverage, Completion: completion, EpisodeDrop: drop}, nil
}

// ---- 用户活跃 ----

func (s *Service) UserActivity(ctx context.Context) ([]UserActivityRow, error) {
	return s.repo.UserActivity(ctx)
}

// ---- 缓存运维 ----

type CacheStatus struct {
	Available     bool
	MediaKeyCount int64
	Hits          int64
	Misses        int64
}

func (s *Service) CacheStatus(ctx context.Context) (CacheStatus, error) {
	if !s.cacheEnabled {
		return CacheStatus{Available: false}, nil
	}
	sp, ok := s.cache.(cache.StatsProvider)
	if !ok {
		return CacheStatus{Available: false}, nil
	}
	st, err := sp.Stats(ctx, cache.PurgePrefixes("")[0])
	if err != nil {
		// Redis 中途挂了: 状态页如实展示"不可用", 而不是 500
		return CacheStatus{Available: false}, nil //nolint:nilerr
	}
	return CacheStatus{Available: true, MediaKeyCount: st.KeyCount, Hits: st.Hits, Misses: st.Misses}, nil
}

// PurgeMediaCache 清一类 (媒体类型, 或 tag = 标签库) 的缓存; resource 为空 = 整个 media 缓存。返回删了几条。
func (s *Service) PurgeMediaCache(ctx context.Context, resource string) (int64, error) {
	if !s.cacheEnabled {
		return 0, ErrCacheUnavailable
	}
	cacheResource, err := cacheResourceOf(resource)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, prefix := range cache.PurgePrefixes(cacheResource) {
		n, err := s.cache.DeleteByPrefix(ctx, prefix)
		if err != nil {
			// Redis 此刻连不上: 与没配同属「清不了」, 让入口回 Unavailable 而不是参数错误
			return total, fmt.Errorf("%w (已删 %d): %v", ErrCacheUnavailable, total, err)
		}
		total += int64(n)
	}
	return total, nil
}

// cacheResourceOf 把后台的叫法 (媒体类型 / tag) 换成缓存 key 里的资源名; 空 = 整个 media 缓存。
func cacheResourceOf(resource string) (string, error) {
	if resource == "" || resource == cache.ResourceTag {
		return resource, nil
	}
	t, err := lookupMediaTable(resource)
	if err != nil {
		return "", err
	}
	// ⛔ 空资源名拼出的是整个 media 缓存的前缀: 没有缓存的类型必须在这里拒绝, 不能落到「清全部」
	if t.CacheResource == "" {
		return "", fmt.Errorf("%w: %s", ErrNoMediaCache, resource)
	}
	return t.CacheResource, nil
}

// cachePurgeLimit 改完资料后清缓存最多等多久: 资料已经存上了, 不能让人一直等着 Redis。
const cachePurgeLimit = 3 * time.Second

// RefreshMediaCache 实现 mediaCacheRefresher。
// 没配 Redis 时 media 也没有缓存 (两个服务看同一个变量), 没有要清的; 没有查询缓存的类型 (音乐、音声) 同理。
func (s *Service) RefreshMediaCache(ctx context.Context, t mediaTable) time.Duration {
	if !s.cacheEnabled || t.CacheResource == "" {
		return 0
	}
	// 资料已经提交: 就算这时浏览器走了, 也要把缓存清完
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cachePurgeLimit)
	defer cancel()
	if _, err := s.PurgeMediaCache(ctx, t.Type); err != nil {
		slog.WarnContext(ctx, "资料已保存, 但主站的查询缓存没清掉, 要等它自己过期", "media_type", t.Type, "stale_for", s.cacheTTL, "err", err)
		return s.cacheTTL
	}
	return 0
}

// clamp: <=0 取默认, 超上限截断。
func clamp(v, def, max int) int {
	if v <= 0 {
		return def
	}
	if v > max {
		return max
	}
	return v
}
