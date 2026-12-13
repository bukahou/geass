package uraanime

import (
	"context"
	"strconv"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/cache"
)

// cachedRepository 给 Repository 套一层查询缓存 (装饰器)。
//
// 只缓存筛选器选项这一档 —— 无入参的全表聚合 (DISTINCT/GROUP BY):
// key 空间是常数、命中率接近 100%、只在入库时才变、且不含任何计数字段。
// 计数 (view_count / favorite_count) 必须实时, 绝不进缓存。
//
// 其余方法不覆盖, 由内嵌的 Repository 原样透传 (详情/列表/批量属第 2、3 档尚未实现;
// Search 参数无界; Random 缓存会破坏语义; Increment/Decrement 是写操作)。
//
// ⚠️ 内嵌而非逐个实现, 意味着 Repository 将来新增方法会自动走无缓存路径 ——
// 这是刻意的: 默认不缓存, 要缓存必须显式写出来。
type cachedRepository struct {
	Repository // 内嵌: 未覆盖的方法自动透传
	cache      cache.Cache
	ttl        shared.CacheTTL
}

// NewCachedRepository 用缓存装饰一个 Repository。
// 传 cache.NewNoopCache() 即等价于不加缓存 —— 本地与生产因此走同一条代码路径。
func NewCachedRepository(inner Repository, c cache.Cache, ttl shared.CacheTTL) Repository {
	return &cachedRepository{Repository: inner, cache: c, ttl: ttl}
}

const resourceName = cache.ResourceUraAnime

func (r *cachedRepository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_tag_ids"), r.ttl,
		func() ([]int64, error) { return r.Repository.ListUsedTagIDs(ctx) })
}

func (r *cachedRepository) ListUsedSeries(ctx context.Context) ([]string, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_series"), r.ttl,
		func() ([]string, error) { return r.Repository.ListUsedSeries(ctx) })
}

func (r *cachedRepository) ListUsedMakers(ctx context.Context) ([]string, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_makers"), r.ttl,
		func() ([]string, error) { return r.Repository.ListUsedMakers(ctx) })
}

func (r *cachedRepository) ListUsedYears(ctx context.Context) ([]string, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "used_years"), r.ttl,
		func() ([]string, error) { return r.Repository.ListUsedYears(ctx) })
}

// ListFacetWorks 维度统计的素材 (全表按维度取窄行): 只随入库变化, 与筛选器选项同一档。
func (r *cachedRepository) ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKeyArg(resourceName, shared.FacetWorksCacheMethod, strconv.Itoa(int(dim))), r.ttl,
		func() ([]shared.FacetWork, error) { return r.Repository.ListFacetWorks(ctx, dim) })
}

// ListReleaseYearCounts 各年份作品数 (无入参的全表聚合)。
func (r *cachedRepository) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "release_year_counts"), r.ttl,
		func() ([]shared.YearCount, error) { return r.Repository.ListReleaseYearCounts(ctx) })
}
