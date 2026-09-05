package model

import "testing"

// TestStatus_白名单而非黑名单 补的是 permission_test.go 那两个测试【够不到】的一格。
//
// ⚠️ 模型层的白名单本来就是对的, 也早已有测试(零值 / ParseStatus 兜底)。
// 2026-09-05 的缺陷不在模型, 而在【调用点】: 两条登录路径各自写了
// `user.Status == model.StatusBanned`, 根本没走 CanLogin。
// ⛔ 所以本测试不要被当成"登录状态已经守住了"—— 真正的守卫在
// login_guard_integration_test.go 里那个走真库的版本(CI 会跳过)。
//
// ⚠️⚠️ 2026-09-05 生产实测: 两条登录路径当时写的都是
// `user.Status == model.StatusBanned`(黑名单), 于是 status=0 的
// 停用账号可以照常登录, 拿到 token 后 /api/user/info 与
// /api/history/list 全部可用 —— "停用"当时【只影响刷新, 不影响重新登录】。
//
// ⭐ 下面这个未知状态是关键: 黑名单会放行它, 白名单不会。
// 一旦有人把判据写回 `!= StatusBanned`, 这里就红。
func TestStatus_白名单而非黑名单(t *testing.T) {
	cases := []struct {
		s        Status
		canLogin bool
		why      string
	}{
		{StatusActive, true, "唯一允许登录的状态"},
		{StatusInactive, false, "停用 —— 黑名单写法会漏放这个"},
		{StatusBanned, false, "封禁"},
		{Status(99), false, "⭐ 将来新增的未知状态必须默认【不能】登录"},
	}
	for _, c := range cases {
		if got := c.s.CanLogin(); got != c.canLogin {
			t.Errorf("Status(%d).CanLogin() = %v, want %v —— %s",
				c.s, got, c.canLogin, c.why)
		}
	}
}
