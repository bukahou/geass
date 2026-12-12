package movie

import (
	"context"
	"fmt"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 组合筛选各选项的部数 = 同一条件下 ListByFilter 的总数; 维度值与 ListBy<维度> 命中同一批; 排序翻页不跳不重。
// 规则在 mediatest.CheckFilter; 这里只把装置写进 movie / movie_tags。
func TestDB_组合筛选(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "movie_tags", "movie")
	// 线上有的写法: 逗号后带空格、整格两端带空格、合拍片多国家
	works := mediatest.FilterFixture(map[shared.FacetDim][]string{
		shared.DimDirector: {"诺兰", "诺兰,乔纳森·诺兰", "张艺谋", "", "诺兰", "a", "b", "张艺谋, 诺兰", "c", "", "d", "e"},
		shared.DimActor:    {"安妮,马修", "芦田爱菜, 冈田将生", " 冈田将生 ,巩俐", "安妮", "", "冈田将生x", "f", "g", "冈田将生", "h", "", "安妮"},
		shared.DimCountry:  {"US,GB", "US", " CN ", "US,US", "JP", "GB , FR", "", "US", "CN", "JP", "US", ""},
	})
	for _, w := range works {
		err := db.Table("movie").Create(map[string]any{
			"id": w.ID, "title_cn": fmt.Sprintf("f%03d", w.ID), "media_folder": "/m/",
			"director": mediatest.NullIfEmpty(w.Dims[shared.DimDirector]), "actors": mediatest.NullIfEmpty(w.Dims[shared.DimActor]),
			"country": mediatest.NullIfEmpty(w.Dims[shared.DimCountry]), "rating": w.RatingValue(),
			"release_date": w.ReleaseDate(), "created_at": w.CreatedAt(),
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", w.ID, err)
		}
	}
	mediatest.InsertWorkTags(t, db, "movie_tags", "movie_id", works)
	repo := NewRepository(db)
	ids := func(items []*Movie, n int64, err error) ([]int64, int64, error) {
		out := make([]int64, 0, len(items))
		for _, m := range items {
			out = append(out, m.ID)
		}
		return out, n, err
	}
	byDim := func(list func(ctx context.Context, v string, offset, limit int) ([]*Movie, int64, error)) func(ctx context.Context, v string) ([]int64, error) {
		return func(ctx context.Context, v string) ([]int64, error) {
			out, _, err := ids(list(ctx, v, 0, 100))
			return out, err
		}
	}
	mediatest.CheckFilter(t, mediatest.FilterCase{
		Works: works,
		List: func(ctx context.Context, f shared.Filter, offset, limit int) ([]int64, int64, error) {
			return ids(repo.ListByFilter(ctx, f, offset, limit))
		},
		Counts: repo.CountFilterOptions,
		Sorts:  []shared.FilterSort{shared.SortAdded, shared.SortReleased, shared.SortRating},
		ByFacet: map[shared.FacetDim]func(ctx context.Context, value string) ([]int64, error){
			shared.DimDirector: byDim(repo.ListByDirector),
			shared.DimActor:    byDim(repo.ListByActor),
			shared.DimCountry:  byDim(repo.ListByCountry),
		},
		Probes: map[shared.FacetDim][]string{
			shared.DimDirector: {"诺兰", "张艺谋"},
			shared.DimActor:    {"冈田将生", "安妮"},
			shared.DimCountry:  {"US", "GB", "CN"},
		},
	})
}
