package tag

import (
	"context"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/cache"
)

// cachedRepository 给 tag Repository 套查询缓存。
//
// tag 是全站调用最频繁的一个 (7 天 92 次 ListByIDs, 居首), 而它查的是【标签名字】——
// 一份近乎不可变的字典 (全站约 190 个标签)。命中率与收益都是最高的。
//
// 三个方法全部缓存, 但 key 设计不同:
//   - ListAll     无参数 → 固定 key
//   - ListByType  一个字符串参数 → key 带该参数
//   - ListByIDs   ID 列表 → key 带【排序去重后】的哈希 (见 cache.OptsKeyIDs 的说明)
type cachedRepository struct {
	Repository // 内嵌: 未覆盖的方法自动透传
	cache      cache.Cache
	ttl        shared.CacheTTL
}

// NewCachedRepository 用缓存装饰一个 tag Repository。
func NewCachedRepository(inner Repository, c cache.Cache, ttl shared.CacheTTL) Repository {
	return &cachedRepository{Repository: inner, cache: c, ttl: ttl}
}

const resourceName = cache.ResourceTag

func (r *cachedRepository) ListAll(ctx context.Context) ([]*Tag, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKey(resourceName, "all"), r.ttl,
		func() ([]*Tag, error) { return r.Repository.ListAll(ctx) })
}

func (r *cachedRepository) ListByType(ctx context.Context, tagType string) ([]*Tag, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKeyArg(resourceName, "by_type", tagType), r.ttl,
		func() ([]*Tag, error) { return r.Repository.ListByType(ctx, tagType) })
}

func (r *cachedRepository) ListByIDs(ctx context.Context, ids []int64) ([]*Tag, error) {
	return cache.Fetch(ctx, r.cache, cache.OptsKeyIDs(resourceName, "by_ids", ids), r.ttl,
		func() ([]*Tag, error) { return r.Repository.ListByIDs(ctx, ids) })
}
