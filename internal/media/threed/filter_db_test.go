package threed

import (
	"context"
	"fmt"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 组合筛选各选项的部数 = 同一条件下 ListByFilter 的总数; 维度值与 ListBy<维度> 命中同一批; 排序翻页不跳不重。
// 规则在 mediatest.CheckFilter; 这里只把装置写进 threed / threed_tags。
func TestDB_组合筛选(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "threed_tags", "threed")
	works := mediatest.FilterFixture(map[shared.FacetDim][]string{
		shared.DimStudio: {"ZMS", "ZMS 2", "", "ZMS", "Hoshi", "", "Hoshi", "", "ZMS", "", "x", ""},
		shared.DimSeries: {"Aria", "Aria", "", "Aria II", "", "Bell", "", "Bell", "", "Aria", "", ""},
	})
	for _, w := range works {
		err := db.Table("threed").Create(map[string]any{
			"id": w.ID, "title": fmt.Sprintf("f%03d", w.ID), "media_folder": "/t/",
			"studio": mediatest.NullIfEmpty(w.Dims[shared.DimStudio]), "series": mediatest.NullIfEmpty(w.Dims[shared.DimSeries]),
			"release_date": w.ReleaseDate(), "created_at": w.CreatedAt(),
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", w.ID, err)
		}
	}
	mediatest.InsertWorkTags(t, db, "threed_tags", "threed_id", works)
	repo := NewRepository(db)
	ids := func(items []*Threed, n int64, err error) ([]int64, int64, error) {
		out := make([]int64, 0, len(items))
		for _, x := range items {
			out = append(out, x.ID)
		}
		return out, n, err
	}
	byDim := func(list func(ctx context.Context, v string, tagIDs []int64, offset, limit int) ([]*Threed, int64, error)) func(ctx context.Context, v string) ([]int64, error) {
		return func(ctx context.Context, v string) ([]int64, error) {
			out, _, err := ids(list(ctx, v, nil, 0, 100))
			return out, err
		}
	}
	mediatest.CheckFilter(t, mediatest.FilterCase{
		Works: works,
		List: func(ctx context.Context, f shared.Filter, offset, limit int) ([]int64, int64, error) {
			return ids(repo.ListByFilter(ctx, f, offset, limit))
		},
		Counts: repo.CountFilterOptions,
		Sorts:  []shared.FilterSort{shared.SortAdded, shared.SortReleased},
		ByFacet: map[shared.FacetDim]func(ctx context.Context, value string) ([]int64, error){
			shared.DimStudio: byDim(repo.ListByStudio),
			shared.DimSeries: byDim(repo.ListBySeries),
		},
		Probes: map[shared.FacetDim][]string{
			shared.DimStudio: {"ZMS", "Hoshi"},
			shared.DimSeries: {"Aria", "Bell"},
		},
	})
}
