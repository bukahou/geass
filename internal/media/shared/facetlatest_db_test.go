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

// ⭐ 入库日 (CreatedAtSiteDateSQL): created_at 存 UTC 墙上时间, 换成 JST 再取日 —— 边界在 UTC 15:00。
// 14:59:59Z = JST 23:59:59 ⇒ 当天; 15:00:00Z = JST 次日 00:00 ⇒ 次日; NULL ⇒ 没有日期。
// 阳性对照: 同一批行裸取 DATE(created_at) 时 15:00 那行是 UTC 当天 (说明换算真的起了作用)。
func TestListFacetWorks_入库日按JST取(t *testing.T) {
	db := testdb.Open(t)
	table := "(SELECT 1 AS id, 'A' AS v, CAST('2026-12-08 14:59:59' AS DATETIME) AS created_at" +
		" UNION ALL SELECT 2, 'B', CAST('2026-12-08 15:00:00' AS DATETIME)" +
		" UNION ALL SELECT 3, 'C', CAST('2026-12-08 20:47:12' AS DATETIME)" +
		" UNION ALL SELECT 4, 'D', NULL) AS w"
	col := DimColumn{Column: "v", Match: MatchExact}
	datesOf := func(latestExpr string) map[int64]string {
		src := FacetSource{Table: table, CoverExpr: "''", YearExpr: "0", VolumeExpr: "0", MakerExpr: "''", OrderExpr: "id", LatestExpr: latestExpr}
		works, err := ListFacetWorks(context.Background(), db, src, col)
		if err != nil {
			t.Fatal(err)
		}
		if len(works) != 4 {
			t.Fatalf("应取回 4 行, 实际 %d", len(works))
		}
		jst := time.FixedZone("JST", 9*3600)
		out := map[int64]string{}
		for _, w := range works {
			if w.Latest != nil {
				out[w.ID] = w.Latest.In(jst).Format(time.DateOnly)
			}
		}
		return out
	}
	got := datesOf(CreatedAtSiteDateSQL)
	want := map[int64]string{1: "2026-12-08", 2: "2026-12-09", 3: "2026-12-09"}
	for id, d := range want {
		if got[id] != d {
			t.Errorf("id=%d 的入库日 %q, 应 %q (全部: %v)", id, got[id], d, got)
		}
	}
	if _, ok := got[4]; ok {
		t.Error("NULL 应读成没有日期")
	}
	if raw := datesOf("created_at"); raw[2] != "2026-12-08" {
		t.Fatalf("对照失效: 裸 DATE(created_at) 应是 UTC 当天 2026-12-08, 实际 %v", raw)
	}
}
