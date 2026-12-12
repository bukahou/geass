package uraanime

import (
	"context"
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
)

// 品牌列表的条件是 dimColumns 的那一个 (按字节精确), 与维度统计、维度页说明同一份; 带题材时再加 AND 子查询。
func TestListByLabel_按字节精确且可带题材(t *testing.T) {
	db, sqls := mediatest.CaptureSQL(t)
	r := &repository{db: db}
	if _, _, err := r.ListByLabel(context.Background(), "Queen Bee", []int64{7, 8}, 0, 20); err != nil {
		t.Fatal(err)
	}
	list := mediatest.ListQuery(t, sqls())
	for _, want := range []string{"label = 'Queen Bee' AND label COLLATE utf8mb4_bin = 'Queen Bee'", "ura_anime_tags", "COUNT(DISTINCT tag_id) = 2"} {
		if !strings.Contains(list, want) {
			t.Errorf("列表 SQL 应含 %q: %s", want, list)
		}
	}
	if strings.Contains(list, "LIKE") {
		t.Errorf("品牌不该用 LIKE (会把互为子串的品牌混在一起): %s", list)
	}
}
