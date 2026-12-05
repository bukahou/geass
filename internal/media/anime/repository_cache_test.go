package anime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bukahou/geass/pkg/cache"
)

// fakeRepo 记录各方法被真实调用的次数, 用于区分"命中缓存"与"回源"。
// 内嵌 Repository 是为了不必实现全部方法 —— 未实现的被调到会 panic,
// 那正是我们想要的信号: 说明装饰器碰了它不该碰的方法。
type fakeRepo struct {
	Repository
	usedTagIDs  int
	usedYears   int
	getByIDHits int
	err         error
}

func (f *fakeRepo) ListUsedTagIDs(context.Context) ([]int64, error) {
	f.usedTagIDs++
	if f.err != nil {
		return nil, f.err
	}
	return []int64{1, 2, 3}, nil
}

func (f *fakeRepo) GetByID(_ context.Context, id int64) (*Anime, error) {
	f.getByIDHits++
	return &Anime{ID: id}, nil
}

func (f *fakeRepo) ListUsedYears(context.Context) ([]string, error) {
	f.usedYears++
	return []string{"2024", "2025"}, nil
}

// memCache 是测试用的最小内存实现。
type memCache struct{ m map[string][]byte }

func newMemCache() *memCache { return &memCache{m: map[string][]byte{}} }

func (c *memCache) Get(_ context.Context, k string) ([]byte, bool)             { v, ok := c.m[k]; return v, ok }
func (c *memCache) Set(_ context.Context, k string, v []byte, _ time.Duration) { c.m[k] = v }
func (c *memCache) DeleteByPrefix(context.Context, string) (int, error)        { return 0, nil }
func (c *memCache) Close() error                                               { return nil }
func (c *memCache) Incr(context.Context, string) (int64, error)                { return 0, nil }

// 被覆盖的方法: 第二次调用必须命中缓存, 不再回源。
func TestCachedRepositoryServesFromCache(t *testing.T) {
	inner := &fakeRepo{}
	r := NewCachedRepository(inner, newMemCache(), time.Hour)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		got, err := r.ListUsedTagIDs(ctx)
		if err != nil || len(got) != 3 {
			t.Fatalf("第 %d 次取值失败: %v %v", i+1, got, err)
		}
	}
	if inner.usedTagIDs != 1 {
		t.Errorf("三次调用应只回源 1 次, 实际 %d 次", inner.usedTagIDs)
	}
}

// 不同方法必须用不同的 key —— key 撞车会让 A 方法读到 B 方法的结果,
// 而那是一种不会报错的静默错误 (类型恰好兼容时尤其危险)。
func TestCachedRepositoryKeysDoNotCollide(t *testing.T) {
	inner := &fakeRepo{}
	c := newMemCache()
	r := NewCachedRepository(inner, c, time.Hour)
	ctx := context.Background()

	if _, err := r.ListUsedTagIDs(ctx); err != nil {
		t.Fatal(err)
	}
	years, err := r.ListUsedYears(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(years) != 2 || years[0] != "2024" {
		t.Fatalf("ListUsedYears 拿到了错误的值 %v —— 可能与 ListUsedTagIDs 撞了 key", years)
	}
	if len(c.m) != 2 {
		t.Errorf("两个方法应产生 2 个不同的 key, 实际 %d 个: %v", len(c.m), keysOf(c))
	}
}

// 回源失败必须原样透出, 且不得写入缓存 (否则一次抖动被固化整个 TTL)。
func TestCachedRepositoryPropagatesError(t *testing.T) {
	wantErr := errors.New("数据库炸了")
	inner := &fakeRepo{err: wantErr}
	c := newMemCache()
	r := NewCachedRepository(inner, c, time.Hour)

	if _, err := r.ListUsedTagIDs(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("应原样返回回源错误, 实际 %v", err)
	}
	if len(c.m) != 0 {
		t.Errorf("失败结果不该写缓存, 实际 %v", keysOf(c))
	}
}

// noop 缓存下必须每次都回源 —— 本地开发的行为等价于"没有缓存"。
func TestCachedRepositoryWithNoopAlwaysLoads(t *testing.T) {
	inner := &fakeRepo{}
	r := NewCachedRepository(inner, cache.NewNoopCache(), time.Hour)
	for i := 0; i < 3; i++ {
		if _, err := r.ListUsedTagIDs(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if inner.usedTagIDs != 3 {
		t.Errorf("noop 下三次调用应回源 3 次, 实际 %d 次", inner.usedTagIDs)
	}
}

// 详情【绝不能】被缓存 —— 详情弹窗要显示实时的观看数/收藏数,
// 缓存会让"点了播放数字不动"。这条是本次设计的硬约束, 用行为直接锁住:
// 连续两次 GetByID 必须产生两次真实回源。
func TestCachedRepositoryDoesNotCacheDetail(t *testing.T) {
	inner := &fakeRepo{}
	r := NewCachedRepository(inner, newMemCache(), time.Hour)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if _, err := r.GetByID(ctx, 42); err != nil {
			t.Fatalf("第 %d 次取详情失败: %v", i+1, err)
		}
	}
	if inner.getByIDHits != 2 {
		t.Errorf("详情必须每次回源 (含实时计数), 期望 2 次实际 %d 次 —— "+
			"若有人给 GetByID 加了缓存, 观看数会被冻住 TTL 之久", inner.getByIDHits)
	}
}

func keysOf(c *memCache) []string {
	out := make([]string, 0, len(c.m))
	for k := range c.m {
		out = append(out, k)
	}
	return out
}
