package account

import (
	"net/url"
	"strings"
	"testing"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
)

// TestSafeNext_原生回调 ⭐ 本次接入唯一新增的安全判定。
//
// 它把 safeNext 从"只认本站路径"放宽到"也认一个自定义 scheme"。放宽一道
// 开放重定向的闸门, 而它一旦失效【不会有任何外部症状】—— 登录照常成功,
// 只是 token 被送去了别的地方。所以必须锁住。
func TestSafeNext_原生回调(t *testing.T) {
	allow := []string{
		"geass://auth/callback",                 // 裸回调
		"geass://auth/callback?then=/anime/123", // 带应用内目标
		"geass://auth/callback?a=1&b=2",
		"/", // 本站路径仍然放行 (web 不受影响)
		"/anime/123",
	}
	for _, s := range allow {
		if !safeNext(s) {
			t.Errorf("应放行却被拒: %q", s)
		}
	}

	deny := []string{
		// —— 自定义 scheme 上的开放重定向 ——
		"geass://evil",                     // 别的 host
		"geass://auth/callback.evil.com",   // 前缀相同, 路径被延长
		"geass://auth/callbackX",           // 差一个字符
		"geass://auth/callback/../../evil", // 路径穿越
		"geass://Auth/Callback",            // 大小写变体不豁免
		"GEASS://auth/callback",            // scheme 大小写变体不豁免
		"xgeass://auth/callback",           // scheme 被前置污染
		" geass://auth/callback",           // 前导空白
		// —— 上游默认策略的经典绕过, 必须依然被拦 ——
		"//evil.com",
		`/\evil.com`,
		"https://evil.com",
		"",
	}
	for _, s := range deny {
		if safeNext(s) {
			t.Errorf("应拒绝却放行: %q  ← 开放重定向", s)
		}
	}
}

// TestIsNative_与_safeNext_一致 isNative 决定 token 往哪送, safeNext 决定放不放行。
// 两者若判定不一致, 就会出现"放行了但当成 web 处理"或反之 —— 后者更危险。
func TestIsNative_与_safeNext_一致(t *testing.T) {
	// 凡是 isNative 认可的, safeNext 必须也放行 (否则永远走不到那个分支)
	for _, s := range []string{"geass://auth/callback", "geass://auth/callback?then=/x"} {
		if isNative(s) && !safeNext(s) {
			t.Errorf("isNative 认可但 safeNext 拒绝: %q", s)
		}
	}
	// 本站路径绝不能被当成原生回调
	for _, s := range []string{"/", "/anime/1", "/auth/callback"} {
		if isNative(s) {
			t.Errorf("本站路径被误判为原生回调: %q", s)
		}
	}
}

// TestFrontendCallbackURL_落点 ⭐ token 到底被送去哪。
//
// 上面两个测试只锁住"判定"。判定对了而分支写错 —— 例如整段原生分支被删掉 ——
// token 会被安静地送去 web 前端: 登录流程照常"成功", App 侧永远收不到回调,
// 而没有任何测试或日志会提到这件事。这个测试锁的是落点本身。
func TestFrontendCallbackURL_落点(t *testing.T) {
	h := &OIDCHandler{frontend: "https://geassv3.bukahou.com"}
	login := &userv1.LoginResponse{
		AccessToken:  "AT",
		RefreshToken: "RT",
	}

	cases := []struct {
		name     string
		next     string
		wantBase string // '#' 之前的部分
	}{
		{"原生裸回调", "geass://auth/callback", "geass://auth/callback"},
		{"原生带应用内目标", "geass://auth/callback?then=/anime/1", "geass://auth/callback?then=/anime/1"},
		{"web 站内路径", "/anime/1", "https://geassv3.bukahou.com/auth/callback"},
		{"web 无 next", "", "https://geassv3.bukahou.com/auth/callback"},
	}

	for _, c := range cases {
		got := h.frontendCallbackURL(login, c.next)
		base, frag, ok := strings.Cut(got, "#")
		if !ok {
			t.Fatalf("%s: 结果里没有 fragment: %q", c.name, got)
		}
		if base != c.wantBase {
			t.Errorf("%s: 落点错了\n  got  %q\n  want %q", c.name, base, c.wantBase)
		}
		// 两个 token 必须在 fragment 里 —— 放进 query 会进访问日志与 Referer
		q, err := url.ParseQuery(frag)
		if err != nil {
			t.Fatalf("%s: fragment 解析失败: %v", c.name, err)
		}
		if q.Get("access_token") != "AT" || q.Get("refresh_token") != "RT" {
			t.Errorf("%s: fragment 里 token 不对: %v", c.name, frag)
		}
		if strings.Contains(base, "AT") || strings.Contains(base, "RT") {
			t.Errorf("%s: token 泄漏到了 fragment 之外: %q", c.name, base)
		}
	}
}

// TestFrontendCallbackURL_原生不夹带next 原生落点【不】再塞 next 参数。
//
// 塞了会让 App 侧多出一个含义重复的字段: next 本身就是它给的回调地址,
// 应用内目标已经在那个地址的 query 里。
func TestFrontendCallbackURL_原生不夹带next(t *testing.T) {
	h := &OIDCHandler{frontend: "https://geassv3.bukahou.com"}
	got := h.frontendCallbackURL(&userv1.LoginResponse{AccessToken: "AT", RefreshToken: "RT"},
		"geass://auth/callback?then=/anime/1")
	_, frag, _ := strings.Cut(got, "#")
	q, _ := url.ParseQuery(frag)
	if q.Has("next") {
		t.Errorf("原生落点不该带 next, 却带了: %q", q.Get("next"))
	}
}
