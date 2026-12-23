package permission

import (
	"slices"
	"testing"
)

// ⭐ TestSet_只精确匹配与单个星号
//
// ⛔ 不做部分通配是一条【安全决定】而不是省事: 匹配器要正确处理分隔符边界、
// 空段、转义, 而每一个疏漏都是一次越权。精确匹配没有边界可言。
//
// 这条测试的作用是: 谁将来加了部分通配, 它会红。
func TestSet_只精确匹配与单个星号(t *testing.T) {
	s := NewSet([]string{"content:adult", "user:manage"})

	t.Run("精确命中", func(t *testing.T) {
		if !s.Has("content:adult") || !s.Has("user:manage") {
			t.Error("精确权限应当命中")
		}
	})

	t.Run("未授予的不命中", func(t *testing.T) {
		if s.Has("content:manage") || s.Has("node:drain") {
			t.Error("未授予的权限不应命中")
		}
	})

	t.Run("⛔ 部分通配必须【不】生效", func(t *testing.T) {
		// 若哪天有人实现了 content:* 的展开, 下面这些会开始命中 —— 那正是要拦的。
		for _, p := range []string{"content:*", "content", "content:", "*:adult", "content:adult:extra"} {
			if s.Has(p) {
				t.Errorf("%q 命中了 —— 说明引入了部分通配匹配, 那是越权的产地", p)
			}
		}
	})

	t.Run("⛔ 前缀/子串不得命中", func(t *testing.T) {
		for _, p := range []string{"content:adul", "content:adultx", "ser:manage"} {
			if s.Has(p) {
				t.Errorf("%q 命中了 —— 匹配退化成了前缀/子串", p)
			}
		}
	})
}

// TestSet_超管
func TestSet_超管(t *testing.T) {
	s := NewSet([]string{All})
	for _, p := range []string{"content:adult", "user:manage", "node:drain", "任何没见过的权限"} {
		if !s.Has(p) {
			t.Errorf("超管应当命中 %q", p)
		}
	}
}

// ⭐ TestSet_空集是正常状态
//
// 普通注册用户的权限集就是空的, 这是 §22.4 的立论。
// ⚠️ 空集⛔不得被当成「还没加载」或「出错了」—— 那种推断会让一次读取故障
// 变成静默降权, 或者更糟: 变成静默放行。
func TestSet_空集是正常状态(t *testing.T) {
	s := NewSet(nil)
	if len(s) != 0 {
		t.Error("nil 应当构造出空集")
	}
	for _, p := range []string{"content:adult", "user:manage", All} {
		if s.Has(p) {
			t.Errorf("空集不应命中任何权限, 却命中了 %q", p)
		}
	}

	// 空集与「有权限」必须可区分, 且 Has 对空集恒假 —— ⛔ 不得因为
	// "没有任何限制" 而放行 (那是把空集读成了通配)。
	s2 := NewSet([]string{})
	if s2.Has(All) {
		t.Error("空集命中了 * —— 空集被当成了通配, 这是越权")
	}
}

// 权限头是逗号分隔的一串: 空白与空项忽略, 头不在 = 没有任何权限。
func TestParseList(t *testing.T) {
	cases := map[string][]string{
		"":                               nil,
		" , ,":                           nil,
		"content:adult":                  {ContentAdult},
		" user:manage , content:adult ,": {ContentAdult, UserManage},
		"user:manage:extra":              nil,
		"*":                              Values(),
	}
	for raw, want := range cases {
		held := ParseList(raw)
		for _, v := range Values() {
			if held.Has(v) != slices.Contains(want, v) {
				t.Errorf("ParseList(%q).Has(%q) = %v", raw, v, held.Has(v))
			}
		}
	}
}

// 每项权限都有叫法, 值不重复; 词表外的值不认。
func TestVocabulary(t *testing.T) {
	seen := map[string]bool{}
	for _, v := range Values() {
		if v == "" || seen[v] {
			t.Errorf("权限值 %q 为空或重复", v)
		}
		seen[v] = true
		if !Known(v) {
			t.Errorf("%q 在词表里却不认", v)
		}
		if label := Label(v); label == "" || label == v {
			t.Errorf("%q 没有叫法", v)
		}
	}
	for _, unknown := range []string{"", "content:*", "content:adult ", "node:drain"} {
		if Known(unknown) {
			t.Errorf("%q 不是登记过的权限, 却认了", unknown)
		}
	}
	if Label("node:drain") != "node:drain" {
		t.Error("不认识的值应原样返回")
	}
}
