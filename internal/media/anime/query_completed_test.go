package anime

import (
	"context"
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
)

// ⭐ 完结筛选在 WHERE 里 (列表与计数两条 SQL 都带), total 因此是筛完的总数; 不设时不加这个条件。
// 阳性对照: 同一个查询不设 IsCompleted 时 SQL 里没有这一列, 设了 false 也照样带上 (false 不是「不筛」)。
func TestQuery_完结筛选在WHERE里(t *testing.T) {
	for _, c := range []struct {
		name string
		f    *bool
		want string
	}{
		{"完结", ptrBool(true), "is_completed = true"},
		{"连载中", ptrBool(false), "is_completed = false"},
		{"不筛", nil, ""},
	} {
		db, sqls := mediatest.CaptureSQL(t)
		r := &repository{db: db}
		if _, _, err := r.Query(context.Background(), QueryFilter{IsCompleted: c.f}, 0, 20); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		all := sqls()
		if len(all) != 2 {
			t.Fatalf("%s: 应有计数与列表两条 SQL, 实际 %q", c.name, all)
		}
		for _, s := range all {
			has := strings.Contains(s, "is_completed =")
			if c.want == "" && has {
				t.Errorf("%s: 不该带完结条件: %s", c.name, s)
			}
			if c.want != "" && !strings.Contains(s, c.want) {
				t.Errorf("%s: 应带 %q: %s", c.name, c.want, s)
			}
		}
	}
}

func ptrBool(b bool) *bool { return &b }
