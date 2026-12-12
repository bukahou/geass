package uraanime

import (
	"context"
	"fmt"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 组合筛选各选项的部数 = 同一条件下 ListByFilter 的总数; 维度值与 ListBy<维度> 命中同一批; 排序翻页不跳不重。
// 规则在 mediatest.CheckFilter; 这里只把装置写进 ura_anime / ura_anime_tags。
func TestDB_组合筛选(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "ura_anime_tags", "ura_anime")
	works := mediatest.FilterFixture(map[shared.FacetDim][]string{
		// 系列 / 制作是 LIKE 包含 (既有口径), 品牌按字节精确
		shared.DimSeries: {"淫獣", "淫獣II", "", "淫獣", "姫騎士", "", "姫騎士", "", "淫獣", "", "", "x"},
		shared.DimMaker:  {"ピンクパイナップル", "ピンクパイナップル", "Queen Bee", "", "Queen Bee", "a", "", "b", "Queen Bee", "c", "", "ピンクパイナップル"},
		shared.DimLabel:  {"SODSTAR", "SODstar", "", "SODSTAR", "", "Queen Bee", "Queen Bee（メディアバンク）", "", "", "SODSTAR", "", ""},
	})
	for _, w := range works {
		err := db.Table("ura_anime").Create(map[string]any{
			"id": w.ID, "title_jp": fmt.Sprintf("f%03d", w.ID), "cover_url": fmt.Sprintf("/ura/f%03d/cover.jpg", w.ID), "media_folder": "/u/",
			"series": mediatest.NullIfEmpty(w.Dims[shared.DimSeries]), "maker": mediatest.NullIfEmpty(w.Dims[shared.DimMaker]),
			"label": mediatest.NullIfEmpty(w.Dims[shared.DimLabel]), "release_date": w.ReleaseDate(), "created_at": w.CreatedAt(),
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", w.ID, err)
		}
	}
	mediatest.InsertWorkTags(t, db, "ura_anime_tags", "ura_anime_id", works)
	repo := NewRepository(db)
	ids := func(items []*UraAnime, n int64, err error) ([]int64, int64, error) {
		out := make([]int64, 0, len(items))
		for _, u := range items {
			out = append(out, u.ID)
		}
		return out, n, err
	}
	byDim := func(list func(ctx context.Context, v string, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error)) func(ctx context.Context, v string) ([]int64, error) {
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
			shared.DimSeries: byDim(repo.ListBySeries),
			shared.DimMaker:  byDim(repo.ListByMaker),
			shared.DimLabel:  byDim(repo.ListByLabel),
		},
		Probes: map[shared.FacetDim][]string{
			shared.DimSeries: {"淫獣", "姫騎士"},
			shared.DimMaker:  {"ピンクパイナップル", "Queen Bee"},
			shared.DimLabel:  {"SODSTAR", "SODstar", "Queen Bee"},
		},
	})
}
