package av

import (
	"context"
	"fmt"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 组合筛选各选项的部数 = 同一条件下 ListByFilter 的总数; 维度值与 ListBy<维度> 命中同一批; 排序翻页不跳不重。
// 规则在 mediatest.CheckFilter; 这里只把装置写进 av / av_tags。

func TestDB_组合筛选(t *testing.T) {
	db := openAVDB(t)
	works := mediatest.FilterFixture(map[shared.FacetDim][]string{
		// 主演是 LIKE 包含 (既有口径): 「神木麗」也命中「神木麗奈」, 两边同一规则就该同一批
		shared.DimActress: {"神木麗,小島みなみ", "神木麗", "小島みなみ", "", "神木麗奈", "a", "b", "神木麗", "c", "小島みなみ, 神木麗", "d", "e"},
		shared.DimMaker:   {"S1 NO.1 STYLE", "S1", "Moodyz", "S1 NO.1 STYLE", "", "Moodyz", "S1 NO.1 STYLE", "x", "y", "S1 NO.1 STYLE", "z", ""},
		shared.DimSeries:  {"系列A", "系列A 2", "", "系列A", "", "", "系列A", "", "", "系列A", "", ""},
		shared.DimLabel:   {"SODSTAR", "SODstar", "SODSTAR", "", "SODSTAR", "", "", "Queen Bee", "Queen Bee（メディアバンク）", "SODSTAR", "", ""},
	})
	for _, w := range works {
		err := db.Table("av").Create(map[string]any{
			"id": w.ID, "code": fmt.Sprintf("F-%03d", w.ID), "actress": w.Dims[shared.DimActress],
			"maker": mediatest.NullIfEmpty(w.Dims[shared.DimMaker]), "series": mediatest.NullIfEmpty(w.Dims[shared.DimSeries]),
			"label": mediatest.NullIfEmpty(w.Dims[shared.DimLabel]), "release_date": w.ReleaseDate(), "created_at": w.CreatedAt(),
			"cover_url": fmt.Sprintf("/av/f%03d/cover.jpg", w.ID), "media_folder": "/av/f/",
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", w.ID, err)
		}
	}
	mediatest.InsertWorkTags(t, db, "av_tags", "av_id", works)
	repo := NewRepository(db)
	ids := func(items []*AV, n int64, err error) ([]int64, int64, error) {
		out := make([]int64, 0, len(items))
		for _, a := range items {
			out = append(out, a.ID)
		}
		return out, n, err
	}
	byDim := func(list func(ctx context.Context, v string, tagIDs []int64, offset, limit int) ([]*AV, int64, error)) func(ctx context.Context, v string) ([]int64, error) {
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
			shared.DimActress: byDim(repo.ListByActress),
			shared.DimMaker:   byDim(repo.ListByMaker),
			shared.DimSeries:  byDim(repo.ListBySeries),
			shared.DimLabel:   byDim(repo.ListByLabel),
		},
		Probes: map[shared.FacetDim][]string{
			shared.DimActress: {"神木麗", "小島みなみ"},
			shared.DimMaker:   {"S1 NO.1 STYLE", "Moodyz"},
			shared.DimSeries:  {"系列A"},
			shared.DimLabel:   {"SODSTAR", "SODstar", "Queen Bee"},
		},
	})
}
