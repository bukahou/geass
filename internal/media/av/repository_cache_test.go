package av

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/media/shared"
)

// countingRepo 记回源次数, 各方法给不同的值。没实现的方法被调到会 panic。
type countingRepo struct {
	Repository
	loads int
}

func (r *countingRepo) ListFacetWorks(_ context.Context, dim shared.FacetDim) ([]shared.FacetWork, error) {
	r.loads++
	return []shared.FacetWork{{ID: int64(dim)}}, nil
}

func (r *countingRepo) ListReleaseYearCounts(context.Context) ([]shared.YearCount, error) {
	r.loads++
	return []shared.YearCount{{Year: 2024, Count: 7}}, nil
}

type mapCache map[string][]byte

func (c mapCache) Get(_ context.Context, k string) ([]byte, bool)             { v, ok := c[k]; return v, ok }
func (c mapCache) Set(_ context.Context, k string, v []byte, _ time.Duration) { c[k] = v }
func (c mapCache) DeleteByPrefix(context.Context, string) (int, error)        { return 0, nil }
func (c mapCache) Incr(context.Context, string) (int64, error)                { return 0, nil }
func (c mapCache) Close() error                                               { return nil }

// 不同方法、同一方法的不同维度各用各的键: 键撞了会让一处静默读到另一处的结果, 类型恰好相同时不报错。
func TestCachedRepository_键不相撞(t *testing.T) {
	inner, store := &countingRepo{}, mapCache{}
	r := NewCachedRepository(inner, store, time.Hour)
	for range 2 { // 第二遍全部命中缓存
		for _, dim := range []shared.FacetDim{1, 2} {
			if got, err := r.ListFacetWorks(t.Context(), dim); err != nil || len(got) != 1 || got[0].ID != int64(dim) {
				t.Fatalf("维度 %d 拿到 %+v, %v", dim, got, err)
			}
		}
		if got, err := r.ListReleaseYearCounts(t.Context()); err != nil || len(got) != 1 || got[0].Count != 7 {
			t.Fatalf("年份拿到 %+v, %v", got, err)
		}
	}
	if len(store) != 3 || inner.loads != 3 {
		t.Errorf("应有 3 个键、各回源 1 次, 实际 %d 个键、回源 %d 次", len(store), inner.loads)
	}
}
