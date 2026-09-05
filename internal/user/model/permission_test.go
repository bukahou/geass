package model

import "testing"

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
	s := NewSet([]string{PermAll})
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
	if !s.IsEmpty() {
		t.Error("nil 应当构造出空集")
	}
	for _, p := range []string{"content:adult", "user:manage", PermAll} {
		if s.Has(p) {
			t.Errorf("空集不应命中任何权限, 却命中了 %q", p)
		}
	}

	// 空集与「有权限」必须可区分, 且 Has 对空集恒假 —— ⛔ 不得因为
	// "没有任何限制" 而放行 (那是把空集读成了通配)。
	s2 := NewSet([]string{})
	if s2.Has(PermAll) {
		t.Error("空集命中了 * —— 空集被当成了通配, 这是越权")
	}
}

func TestSet_HasAny(t *testing.T) {
	s := NewSet([]string{"content:adult"})
	if !s.HasAny("user:manage", "content:adult") {
		t.Error("任一命中即应为真")
	}
	if s.HasAny("user:manage", "content:manage") {
		t.Error("全不命中应为假")
	}
	if NewSet(nil).HasAny("a", "b") {
		t.Error("空集的 HasAny 应恒假")
	}
}

// ⭐ TestStatus_零值不得可登录
//
// 与 binuuid 拒绝零值 UUID、与批次一那个认证绕过是【同一个失效形状】:
// 「默认值恰好等于放行」。
func TestStatus_零值不得可登录(t *testing.T) {
	var zero Status // Go 零值
	if zero.CanLogin() {
		t.Fatal("Status 零值可登录 —— 一个漏赋值的 User{} 就是个能登进来的账号")
	}
	if zero != StatusInactive {
		t.Errorf("零值应当是 StatusInactive, 得到 %v", zero)
	}

	if !StatusActive.CanLogin() {
		t.Error("active 应当可登录")
	}
	if StatusBanned.CanLogin() {
		t.Error("banned 不应可登录")
	}

	// ⭐ 白名单而非黑名单: 一个未来新增的状态必须默认【不可】登录。
	future := Status(99)
	if future.CanLogin() {
		t.Fatal("未知状态可登录 —— CanLogin 写成了黑名单 (s != banned), " +
			"那样将来新增任何状态都会默认放行")
	}
}

func TestParseStatus(t *testing.T) {
	for in, want := range map[string]Status{"active": StatusActive, "inactive": StatusInactive, "banned": StatusBanned} {
		got, ok := ParseStatus(in)
		if !ok || got != want {
			t.Errorf("ParseStatus(%q) = (%v,%v), 期望 (%v,true)", in, got, ok, want)
		}
	}
	// ⚠️ 无法识别时返回 inactive 而不是 active —— 同一条理由。
	got, ok := ParseStatus("不认识的状态")
	if ok {
		t.Error("无法识别的状态应当返回 ok=false")
	}
	if got.CanLogin() {
		t.Error("解析失败的兜底值可登录 —— 又一次「默认值等于放行」")
	}
}
