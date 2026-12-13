package shared

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/testdb"
)

// ⭐ 最新日期在 SQL 里取 DATE(): 同一天不同时刻的两部是同一天 (按日比较, 同日看部数), NULL = 没有日期。
// 读出来的值按站点时区 (JST) 取日期必须还是库里那一天 —— 网关用 shared.DateOf 按 JST 格式化。
// 行放在派生表里, 不依赖任何业务表; 无 GEASS_TEST_DB_DSN 时跳过, CI 必跑。
func TestListFacetWorks_最新日期按日取(t *testing.T) {
	db := testdb.Open(t)
	src := FacetSource{
		Table: "(SELECT 1 AS id, 'A' AS v, CAST('2026-11-27 23:59:59' AS DATETIME) AS c" +
			" UNION ALL SELECT 2, 'A', CAST('2026-11-27 00:00:01' AS DATETIME)" +
			" UNION ALL SELECT 3, 'B', CAST('2026-11-28 08:59:59' AS DATETIME)" +
			" UNION ALL SELECT 4, 'B', NULL" +
			" UNION ALL SELECT 5, 'C', NULL) AS w",
		CoverExpr: "''", YearExpr: "0", VolumeExpr: "0", MakerExpr: "''", OrderExpr: "id DESC", LatestExpr: "c",
	}
	col := DimColumn{Column: "v", Match: MatchExact}
	works, err := ListFacetWorks(context.Background(), db, src, col)
	if err != nil {
		t.Fatal(err)
	}
	if len(works) != 5 {
		t.Fatalf("应取回 5 行 (阳性对照), 实际 %d", len(works))
	}
	jst := time.FixedZone("JST", 9*3600)
	dates := map[int64]string{}
	for _, w := range works {
		if w.Latest != nil {
			dates[w.ID] = w.Latest.In(jst).Format(time.DateOnly)
		}
	}
	want := map[int64]string{1: "2026-11-27", 2: "2026-11-27", 3: "2026-11-28"}
	for id, d := range want {
		if dates[id] != d {
			t.Errorf("id=%d 的日期 %q, 应 %q (全部: %v)", id, dates[id], d, dates)
		}
	}
	if _, ok := dates[4]; ok {
		t.Error("NULL 应读成没有日期")
	}
	stats := AggregateFacetStats(works, col, false, "", 0, FacetOrderLatest)
	if got := valuesOf(stats); len(got) != 3 || got[0] != "B" || got[1] != "A" || got[2] != "C" {
		t.Fatalf("最近更新应为 B (11-28) → A (11-27) → C (没有日期), 实际 %v", got)
	}
	if !stats[1].Latest.Equal(*works[3].Latest) || !works[3].Latest.Equal(*works[4].Latest) {
		t.Fatalf("同一天不同时刻应是同一个值 (DATE() 之后), 实际 %v / %v", works[3].Latest, works[4].Latest)
	}
}
