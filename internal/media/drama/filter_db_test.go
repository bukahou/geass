package drama

import (
	"context"
	"fmt"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 组合筛选各选项的部数 (含完结 / 连载、没有题材、年份未知) = 同一条件下 ListByFilter 的总数;
// 地区与 ListByCountry 命中同一批; 三种排序翻页不跳不重。
// 规则在 mediatest.CheckFilter; 这里只把装置写进 drama / drama_tags。
func TestDB_组合筛选(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "drama_tags", "drama")
	works := mediatest.FilterFixture(map[shared.FacetDim][]string{
		shared.DimCountry: {"CN", "JP", "KR", "CN", "", "US", "JP", "CN", "KR", "JP", "CN", "US"},
	})
	for _, w := range works {
		err := db.Table("drama").Create(map[string]any{
			"id": w.ID, "title_cn": fmt.Sprintf("d%03d", w.ID), "cover_url": "c.jpg", "media_folder": fmt.Sprintf("/drama/%d/", w.ID),
			"country": mediatest.NullIfEmpty(w.Dims[shared.DimCountry]), "rating": w.RatingValue(), "is_completed": w.Completed,
			"release_date": w.ReleaseDate(), "created_at": w.CreatedAt(),
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", w.ID, err)
		}
	}
	mediatest.InsertWorkTags(t, db, "drama_tags", "drama_id", works)
	repo := NewRepository(db)
	ids := func(items []*Drama, n int64, err error) ([]int64, int64, error) {
		out := make([]int64, 0, len(items))
		for _, d := range items {
			out = append(out, d.ID)
		}
		return out, n, err
	}
	mediatest.CheckFilter(t, mediatest.FilterCase{
		Works: works,
		List: func(ctx context.Context, f shared.Filter, offset, limit int) ([]int64, int64, error) {
			return ids(repo.ListByFilter(ctx, f, offset, limit))
		},
		Counts: repo.CountFilterOptions,
		Sorts:  []shared.FilterSort{shared.SortAdded, shared.SortReleased, shared.SortRating},
		ByFacet: map[shared.FacetDim]func(ctx context.Context, value string) ([]int64, error){
			shared.DimCountry: func(ctx context.Context, v string) ([]int64, error) {
				out, _, err := ids(repo.ListByCountry(ctx, v, 0, 100))
				return out, err
			},
		},
		Probes:     map[shared.FacetDim][]string{shared.DimCountry: {"CN", "JP"}},
		Completion: true,
	})
}
