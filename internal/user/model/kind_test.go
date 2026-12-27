package model

import "testing"

// 建号时漏写种类要当场失败: 种类是 0 的账号两种登录都看不见, 建号那一刻没有任何症状。
func TestUser_没写账号种类建不成号(t *testing.T) {
	if err := (&User{Username: "someone", Status: StatusActive}).BeforeCreate(nil); err == nil {
		t.Error("没写种类却放行了")
	}
	for _, kind := range []AccountKind{KindLocal, KindThirdParty} {
		if err := (&User{Kind: kind}).BeforeCreate(nil); err != nil {
			t.Errorf("种类 %d 被拦: %v", kind, err)
		}
	}
}
