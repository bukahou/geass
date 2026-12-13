package anime

import (
	"context"
	"fmt"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 组合筛选各选项的部数 (含完结 / 连载、没有题材、年份未知) = 同一条件下 ListByFilter 的总数;
// 工作室与 ListByStudio 命中同一批 (按字面包含, 联合制作同时命中两家); 三种排序翻页不跳不重。
// 规则在 mediatest.CheckFilter; 这里只把装置写进 anime / anime_tags。
func TestDB_组合筛选(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "anime_tags", "anime")
	// 线上有的写法: 联合制作 "A × B"、名字里带通配符
	works := mediatest.FilterFixture(map[shared.FacetDim][]string{
		shared.DimStudio: {"MAPPA", "WIT STUDIO", "MAPPA × WIT STUDIO", "", "Production I.G", "MAPPA", "100%_Studio", "", "WIT STUDIO", "A-1 Pictures", "MAPPA", "Production I.G"},
	})
	for _, w := range works {
		err := db.Table("anime").Create(map[string]any{
			"id": w.ID, "title_cn": fmt.Sprintf("a%03d", w.ID), "cover_url": "c.jpg", "media_folder": fmt.Sprintf("/anime/%d/", w.ID),
			"studio": mediatest.NullIfEmpty(w.Dims[shared.DimStudio]), "rating": w.RatingValue(), "is_completed": w.Completed,
			"season": fmt.Sprintf("%04d夏", max(w.Year, 2000)), "release_date": w.ReleaseDate(), "created_at": w.CreatedAt(),
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", w.ID, err)
		}
	}
	mediatest.InsertWorkTags(t, db, "anime_tags", "anime_id", works)
	repo := NewRepository(db)
	ids := func(items []*Anime, n int64, err error) ([]int64, int64, error) {
		out := make([]int64, 0, len(items))
		for _, a := range items {
			out = append(out, a.ID)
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
			shared.DimStudio: func(ctx context.Context, v string) ([]int64, error) {
				out, _, err := ids(repo.ListByStudio(ctx, v, 0, 100))
				return out, err
			},
		},
		Probes: map[shared.FacetDim][]string{
			shared.DimStudio: {"MAPPA", "WIT STUDIO", "100%_Studio"},
		},
		Completion: true,
	})
	// 工作室按字面包含: MAPPA 命中联合制作那部 (3); 通配符按字面 (100%_Studio 只命中自己)
	for v, want := range map[string]int64{"MAPPA": 4, "100%_Studio": 1, "WIT": 3} {
		_, n, err := repo.ListByFilter(context.Background(), shared.Filter{Sort: shared.SortAdded, Facets: []shared.FacetCond{{Dim: shared.DimStudio, Value: v}}}, 0, 100)
		if err != nil || n != want {
			t.Errorf("工作室 %q 应命中 %d 部, 实际 %d (%v)", v, want, n, err)
		}
	}
}

// ⭐ 年份是 release_date 的年份 (与其余类型同一个表达式), ⛔ 不是 season 前缀; 多个年份是任一命中 (OR)。
// 装置里 season 与发行年故意不一致: 按 season 前缀筛会得到另一批。
func TestDB_组合筛选_年份按发行日且多选(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "anime_tags", "anime")
	rows := []struct {
		id      int64
		season  string
		release any
	}{
		{1, "2023冬", "2022-12-30"}, // 冬季番在前一年年底首播
		{2, "2023春", "2023-04-05"},
		{3, "2024夏", "2024-07-01"},
		{4, "2025秋", nil},
	}
	for _, r := range rows {
		if err := db.Table("anime").Create(map[string]any{
			"id": r.id, "title_cn": fmt.Sprintf("y%d", r.id), "cover_url": "c.jpg", "media_folder": fmt.Sprintf("/y/%d/", r.id),
			"season": r.season, "release_date": r.release,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := NewRepository(db)
	list := func(f shared.Filter) []int64 {
		t.Helper()
		f.Sort = shared.SortAdded
		items, n, err := repo.ListByFilter(context.Background(), f, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]int64, 0, len(items))
		for _, a := range items {
			out = append(out, a.ID)
		}
		if int(n) != len(out) {
			t.Fatalf("总数 %d 与张数 %d 不一致", n, len(out))
		}
		return out
	}
	if got := list(shared.Filter{Years: []int{2022}}); len(got) != 1 || got[0] != 1 {
		t.Errorf("2022 应命中 1 (2022-12-30 首播的冬季番), 实际 %v", got)
	}
	if got := list(shared.Filter{Years: []int{2023}}); len(got) != 1 || got[0] != 2 {
		t.Errorf("2023 应只命中 2 (⛔ 不按 season 前缀), 实际 %v", got)
	}
	if got := list(shared.Filter{Years: []int{2022, 2024}}); len(got) != 2 {
		t.Errorf("2022 + 2024 应任一命中 (1 与 3), 实际 %v", got)
	}
	if got := list(shared.Filter{YearUnknown: true}); len(got) != 1 || got[0] != 4 {
		t.Errorf("年份未知应命中 4, 实际 %v", got)
	}
}
