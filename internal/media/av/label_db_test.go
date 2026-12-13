package av

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/testdb"
)

// 落库测试: 品牌 (label) 排名上每个取值的部数 = 拿它去 ListByLabel 查到的总数 = 维度页说明的部数。
// 测试库由 scripts/ci_test_schema.sh 按 schema.sql 建; 没有 GEASS_TEST_DB_DSN 时本地跳过, CI 必跑。

type avRow struct {
	id    int64
	label string
	tags  []int64
}

// openAVDB 连测试库并清空 av / av_tags。⛔ 库名不含 test 时拒绝 (清表是破坏性的)。
func openAVDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.Open(t)
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(name, "test") {
		t.Fatalf("库名 %q 不像测试库, 拒绝清表", name)
	}
	for _, table := range []string{"av_tags", "av"} {
		if err := db.Exec("DELETE FROM " + table).Error; err != nil {
			t.Fatalf("清空 %s 失败 (测试库没按 schema.sql 建表?): %v", table, err)
		}
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM av_tags")
		db.Exec("DELETE FROM av")
	})
	return db
}

func insertAVs(t *testing.T, db *gorm.DB, rows ...avRow) {
	t.Helper()
	for _, r := range rows {
		var label any
		if r.label != "" {
			label = r.label
		}
		err := db.Table("av").Create(map[string]any{
			"id": r.id, "code": fmt.Sprintf("T-%03d", r.id), "actress": "a", "label": label,
			"cover_url": fmt.Sprintf("/av/t%03d/cover.jpg", r.id), "media_folder": "/av/t/",
			"release_date": fmt.Sprintf("2024-01-%02d", r.id),
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", r.id, err)
		}
		for _, tag := range r.tags {
			if err := db.Exec("INSERT INTO av_tags (av_id, tag_id) VALUES (?, ?)", r.id, tag).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
}

// 线上见过的写法: 只差大小写的两种写法 (列的排序规则不分大小写)、互为子串的两个品牌。
var labelFixture = []avRow{
	{id: 1, label: "SODSTAR", tags: []int64{7}},
	{id: 2, label: "SODSTAR", tags: []int64{7, 8}},
	{id: 3, label: "SODstar", tags: []int64{8}},
	{id: 4, label: "Queen Bee"},
	{id: 5, label: "Queen Bee（メディアバンク）", tags: []int64{7}},
	{id: 6},
}

func TestDB_品牌排名部数等于点进去的总数(t *testing.T) {
	db := openAVDB(t)
	insertAVs(t, db, labelFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	ctx := context.Background()

	stats, err := svc.ListFacetStats(ctx, shared.DimLabel, "", 0, shared.FacetOrderCount)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, s := range stats {
		got[s.Value] = s.Count
		p, err := svc.ListByLabel(ctx, s.Value, nil, 1, 50)
		if err != nil {
			t.Fatal(err)
		}
		if p.Total != int64(s.Count) {
			t.Errorf("品牌 %q: 排名 %d 部, 点进去 %d 部", s.Value, s.Count, p.Total)
		}
		sum, err := svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimLabel, Value: s.Value})
		if err != nil {
			t.Fatal(err)
		}
		if sum.Count != s.Count {
			t.Errorf("品牌 %q: 排名 %d 部, 说明 %d 部", s.Value, s.Count, sum.Count)
		}
	}
	// 阳性对照: 大小写两种写法各自成项, 子串不混。
	want := map[string]int{"SODSTAR": 2, "SODstar": 1, "Queen Bee": 1, "Queen Bee（メディアバンク）": 1}
	if len(got) != len(want) {
		t.Fatalf("应有 %d 个品牌, 实际 %v", len(want), got)
	}
	for v, n := range want {
		if got[v] != n {
			t.Errorf("%q 应是 %d 部, 实际 %d (全部 %v)", v, n, got[v], got)
		}
	}

	// 再带题材 (AND): SODSTAR 里同时含 7、8 的只有 2。
	p, err := svc.ListByLabel(ctx, "SODSTAR", []int64{7, 8}, 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 1 || len(p.Items) != 1 || p.Items[0].ID != 2 {
		t.Fatalf("SODSTAR + 题材 7,8 应只有 2, 实际 total=%d %+v", p.Total, p.Items)
	}
}
