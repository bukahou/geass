package model

import "testing"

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
