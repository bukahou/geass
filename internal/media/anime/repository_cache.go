package anime

import (
	"context"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/cache"
)

// cachedRepository 给 Repository 套一层查询缓存 (装饰器)。
//
// # 只缓存筛选器选项这一档
//
// 覆盖的都是 ListUsed* 这类【无入参的全表聚合】:
//   - key 空间是常数, 命中率接近 100%
//   - DISTINCT / GROUP BY 全表, 是最贵的一类 SQL
//   - 只在入库时才会变, 而入库是手动批量触发的低频操作
//   - 不含 view_count / favorite_count —— 计数必须实时, 绝不进缓存
//
// 其余方法【不覆盖】, 由内嵌的 Repository 原样透传:
//   - 详情 / 列表 / 批量按 ID —— 属第 2、3 档, 尚未实现
//   - Search —— 参数无界
//   - Random —— 缓存会破坏"随机"语义
//   - Increment / Decrement —— 写操作
//
// ⚠️ 内嵌而非逐个实现, 意味着 Repository 将来新增方法时会自动走无缓存路径 ——
// 这是刻意的: 默认不缓存, 要缓存必须显式写出来。
type cachedRepository struct {
	Repository // 内嵌: 未覆盖的方法自动透传
	cache      cache.Cache
	ttl        shared.CacheTTL
}

// NewCachedRepository 用缓存装饰一个 Repository。
//
// 传 cache.NewNoopCache() 即等价于不加缓存 —— 本地开发与生产因此走同一条代码路径,
// 而不是靠 if 分支绕开缓存逻辑。
func NewCachedRepository(inner Repository, c cache.Cache, ttl shared.CacheTTL) Repository {
	return &cachedRepository{Repository: inner, cache: c, ttl: ttl}
}

const resourceName = cache.ResourceAnime

func (r *cachedRepository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_tag_ids"), r.ttl,
		func() ([]int64, error) { return r.Repository.ListUsedTagIDs(ctx) })
}

func (r *cachedRepository) ListUsedTypes(ctx context.Context) ([]string, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_types"), r.ttl,
		func() ([]string, error) { return r.Repository.ListUsedTypes(ctx) })
}

func (r *cachedRepository) ListUsedStudios(ctx context.Context) ([]string, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_studios"), r.ttl,
		func() ([]string, error) { return r.Repository.ListUsedStudios(ctx) })
}

func (r *cachedRepository) ListUsedSeasons(ctx context.Context) ([]string, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_seasons"), r.ttl,
		func() ([]string, error) { return r.Repository.ListUsedSeasons(ctx) })
}

func (r *cachedRepository) ListUsedYears(ctx context.Context) ([]string, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_years"), r.ttl,
		func() ([]string, error) { return r.Repository.ListUsedYears(ctx) })
}
