package drama

import (
	"context"
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// drama 的组合筛选走 shared.FilterSource 的同一组条件 (落库核对见 filter_db_test.go)。
// 这里核对生成的 SQL: 关联表 / 外键 / 地区列 / 评分排序都是 drama 自己的。
func TestListByFilter_SQL(t *testing.T) {
	db, sqls := mediatest.CaptureSQL(t)
	r := &repository{db: db}
	f := shared.Filter{Sort: shared.SortRating, TagIDs: []int64{4}, Years: []int{2019}, Facets: []shared.FacetCond{{Dim: shared.DimCountry, Value: "JP"}}}
	if err := filterSource.Validate(dimColumns, f); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.ListByFilter(context.Background(), f, 0, 20); err != nil {
		t.Fatal(err)
	}
	list := mediatest.ListQuery(t, sqls())
	for _, want := range []string{"FROM `drama`", "drama_tags", "drama.id IN (SELECT drama_id", "YEAR(release_date) IN (2019)", "country = 'JP'", "ORDER BY rating DESC"} {
		if !strings.Contains(list, want) {
			t.Errorf("列表 SQL 缺 %q: %s", want, list)
		}
	}
	if _, _, err := r.ListByFilter(context.Background(), shared.Filter{Sort: shared.SortAdded, NoTags: true, YearUnknown: true}, 0, 20); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(sqls(), "\n")
	for _, want := range []string{"drama.id NOT IN (SELECT drama_id FROM `drama_tags`)", "release_date IS NULL", "ORDER BY created_at DESC"} {
		if !strings.Contains(all, want) {
			t.Errorf("SQL 缺 %q: %s", want, all)
		}
	}
}
