package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bukahou/geass/pkg/cache"
)

// ErrCacheUnavailable: 缓存运维操作在 Redis 未接通时的统一错误。
var ErrCacheUnavailable = errors.New("缓存未启用或不可达")

// ErrNoMediaCache: 按类型清缓存时, 该类型没有查询缓存 (注册表里 CacheResource 为空)。
var ErrNoMediaCache = errors.New("该类型没有查询缓存")

// Service 缓存运维: 看 media 的查询缓存现在怎么样、清掉它 (运维页的部分见 cache_service.go)。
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
