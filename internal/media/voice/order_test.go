package voice

import (
	"strings"
	"testing"
)

// ⭐⭐ 这条钉的是【翻页跳行/重复】那一类静默失败。
//
// 本端点是 offset 游标分页 ⇒ 只有排序是【全序】时翻页才稳。
// 排序键 (系列最新时刻, 系列, 集号) 在同刻导入的簇里可能并列 ——
// 末尾那个 voice.id ASC 是唯一能兜住它的键, 去掉它不会报任何错,
// 只会让用户翻页时看到重复或漏掉的条目。
func Test系列聚合排序_必须带第二稳定键(t *testing.T) {
	if !strings.HasSuffix(strings.TrimSpace(seriesGroupedOrder), "voice.id ASC") {
		t.Fatalf("排序必须以 voice.id ASC 收尾 (offset 分页下它是唯一的 tiebreaker), 实际: %s", seriesGroupedOrder)
	}
	// 阳性对照: 常量确实是那条排序, 而不是空串让断言恒过。
	for _, want := range []string{"IFNULL(g.mx", "voice.episode_no ASC"} {
		if !strings.Contains(seriesGroupedOrder, want) {
			t.Fatalf("排序里缺 %q —— 这条测试就失去了判别力: %s", want, seriesGroupedOrder)
		}
	}
}

// ⚠️ ORDER BY 里引用的别名必须真的由 JOIN 提供, 否则是运行时 SQL 错误
// (编译期看不出来, 单测若不连库也看不出来 —— 所以至少把"名字对得上"钉住)。
func Test系列聚合排序_引用的别名由JOIN提供(t *testing.T) {
	if !strings.Contains(seriesGroupJoin, ") g ON g.series = voice.series AND g.studio_key = ") {
		t.Fatalf("JOIN 的别名不是 g 或关联列不对: %s", seriesGroupJoin)
	}
	for _, col := range []string{"g.mx", "g.mid", "g.studio_key"} {
		if col == "g.studio_key" {
			if !strings.Contains(seriesGroupJoin, "AS studio_key") {
				t.Errorf("ON 用了 g.studio_key, 但子查询里没有 AS studio_key")
			}
			continue
		}
		if !strings.Contains(seriesGroupedOrder, col) {
			continue
		}
		alias := strings.TrimPrefix(col, "g.")
		if !strings.Contains(seriesGroupJoin, "AS "+alias) {
			t.Errorf("ORDER BY 用了 %s, 但 JOIN 里没有 AS %s", col, alias)
		}
	}
}

// ⛔ 单作 (series 为空) 不该被聚合进任何组 —— JOIN 的子查询必须把它们排除,
// 否则所有单作会被当成"同一个空系列"绑在一起, 按集号(全 0)排成一坨。
func Test系列聚合排序_单作不参与聚合(t *testing.T) {
	if !strings.Contains(seriesGroupJoin, "series IS NOT NULL AND series <> ''") {
		t.Fatalf("聚合子查询必须排除空系列, 否则单作会被绑成一组: %s", seriesGroupJoin)
	}
}
