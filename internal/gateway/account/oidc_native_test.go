package account

import "testing"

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
