package clip

import (
	"context"
	"fmt"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 组合筛选各选项的部数 = 同一条件下 ListByFilter 的总数; 维度值与 ListBy<维度> 命中同一批; 排序翻页不跳不重。
// 规则在 mediatest.CheckFilter; 这里只把装置写进 clip / clip_tags。
// 年份 / 发布排序在下游照样做得到 (网关不对 clip 开放, 见网关的能力表), 这里一并核对。
func TestDB_组合筛选(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "clip_tags", "clip")
	works := mediatest.FilterFixture(map[shared.FacetDim][]string{
		shared.DimActor: {"小A,小B", "小A", "小B, 小C", "", "小A", "小Ax", "", "小C", " 小A ", "", "小B", ""},
	})
	for _, w := range works {
		err := db.Table("clip").Create(map[string]any{
			"id": w.ID, "title": fmt.Sprintf("f%03d", w.ID), "media_folder": "/c/",
			"actors": mediatest.NullIfEmpty(w.Dims[shared.DimActor]), "release_date": w.ReleaseDate(), "created_at": w.CreatedAt(),
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", w.ID, err)
		}
	}
	mediatest.InsertWorkTags(t, db, "clip_tags", "clip_id", works)
	repo := NewRepository(db)
	ids := func(items []*Clip, n int64, err error) ([]int64, int64, error) {
		out := make([]int64, 0, len(items))
		for _, x := range items {
			out = append(out, x.ID)
		}
		return out, n, err
	}
	mediatest.CheckFilter(t, mediatest.FilterCase{
		Works: works,
		List: func(ctx context.Context, f shared.Filter, offset, limit int) ([]int64, int64, error) {
			return ids(repo.ListByFilter(ctx, f, offset, limit))
		},
		Counts: repo.CountFilterOptions,
		Sorts:  []shared.FilterSort{shared.SortAdded, shared.SortReleased},
		ByFacet: map[shared.FacetDim]func(ctx context.Context, value string) ([]int64, error){
			shared.DimActor: func(ctx context.Context, v string) ([]int64, error) {
				out, _, err := ids(repo.ListByActor(ctx, v, nil, 0, 100))
				return out, err
			},
		},
		Probes: map[shared.FacetDim][]string{shared.DimActor: {"小A", "小B", "小C"}},
	})
}
