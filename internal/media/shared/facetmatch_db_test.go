package shared

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/namelist"
	"github.com/bukahou/geass/internal/testdb"
)

// ⭐⭐ 排名上的部数 = 点进去的总数: 计数 (AggregateFacetStats 按 DimColumn.Values 拆、按原串分组) 与
// 列表的匹配 (DimColumn.Where, 拼在 SQL 里) 必须是同一个「相等」。
// 这一条只有真库判得了 (空白、排序规则的大小写都在 SQL 里), 所以在真库上逐个取值核对:
// 对每个统计出来的取值, 用 Where 去数这些行, 数出来的必须等于它的 count。
//
// 行放在派生表里 (SELECT ? AS raw UNION ALL …), 不依赖任何业务表; 无 GEASS_TEST_DB_DSN 时跳过, CI 必跑。
func TestFacetMatch_计数等于匹配到的行数(t *testing.T) {
	db := testdb.Open(t)
	cases := []struct {
		name string
		col  DimColumn
		rows []string
		// 阳性对照: 这几个取值的 count 必须是这里写的数 —— 证明数据里确实有要防的那种写法, 不是在干净数据上空转。
		want map[string]int
	}{
		{
			name: "逗号多值 (movie 导演 / 演员 / 国家、clip 出演)",
			col:  DimColumn{Column: "raw", Match: MatchCommaSet, Sep: namelist.Comma},
			rows: []string{"US,GB", "US", "芦田爱菜, 冈田将生, 松重丰", " 冈田将生 ", "GB ,  FR", "US,US", "A,,B", "冈田将生x"},
			want: map[string]int{"US": 3, "GB": 2, "冈田将生": 2, "FR": 1, "冈田将生x": 1},
		},
		{
			name: "按字节精确 (av / uraanime 品牌)",
			col:  DimColumn{Column: "raw", Match: MatchExactBinary},
			rows: []string{"SODSTAR", "SODSTAR", "SODstar", "Queen Bee", "Queen Bee（メディアバンク）", "DEEP’S", "DEEP’S 3号店"},
			want: map[string]int{"SODSTAR": 2, "SODstar": 1, "Queen Bee": 1, "DEEP’S": 1},
		},
		{
			name: "顿号多值 (voice 作者)",
			col:  DimColumn{Column: "raw", Match: MatchSepList, Sep: namelist.IdeographicComma},
			rows: []string{"小烟、小琳", "小烟", "小烟儿"},
			want: map[string]int{"小烟": 2, "小烟儿": 1},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			works := make([]FacetWork, 0, len(c.rows))
			for i, r := range c.rows {
				works = append(works, FacetWork{ID: int64(i + 1), Raw: r})
			}
			stats := AggregateFacetStats(works, c.col, false, "", 0, FacetOrderCount)
			got := map[string]int{}
			for _, s := range stats {
				got[s.Value] = s.Count
				if n := countMatching(t, db, c.col, c.rows, s.Value); n != s.Count {
					t.Errorf("取值 %q: 计数 %d, 但拿它去匹配查到 %d 行", s.Value, s.Count, n)
				}
			}
			for v, n := range c.want {
				if got[v] != n {
					t.Errorf("阳性对照 %q: 计数应为 %d, 实际 %d (全部 %v)", v, n, got[v], got)
				}
			}
		})
	}
}

// countMatching 在由 rows 组成的派生表上数「这一列匹配 value」的行数 (条件就是 ListBy<维度> 的那一个)。
func countMatching(t *testing.T, db *gorm.DB, col DimColumn, rows []string, value string) int {
	t.Helper()
	parts := make([]string, len(rows))
	args := make([]any, len(rows))
	for i, r := range rows {
		parts[i] = "SELECT ? AS raw"
		args[i] = r
	}
	// 派生表的列沿用连接的排序规则 (测试库与线上库都是 utf8mb4_general_ci, 不分大小写) —— 正是要防的那种。
	q := db.Table("("+strings.Join(parts, " UNION ALL ")+") AS t", args...)
	var n int64
	if err := col.Where(q, value).Count(&n).Error; err != nil {
		t.Fatalf("匹配 %q 失败: %v", value, err)
	}
	return int(n)
}
