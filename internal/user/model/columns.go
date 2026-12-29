package model

// 列名常量。
//
// # ⚠️ 为什么需要它们 —— 一个把三个功能同时打坏的真实事故
//
// 2026-09-05 生产实测发现三处写路径在拿【已经不存在的列名】拼 SQL:
//
//	Update("password", ...)  → 表里是 password_hash   → 改密 500 · 找回密码 500
//	Updates{"name": ...}     → 表里是 display_name    → 改资料 500
//	Update("role", ...)      → 该列已随权限表化被删除 → 死方法, 引用不存在的列
//
// 成因是阶段 A 重建 users 时改了列名, 而这些查询把列名【硬写成字符串字面量】——
// 编译器看不见字符串, GORM 也要到运行时执行那条 SQL 才报 1054。
// 于是三个用户可见的功能坏了整整一天, 没有任何测试变红。
//
// # ⭐ 常量本身不解决问题, 常量 + 测试才解决
//
// 把字面量换成常量, 只是把"多处硬写"收敛成"一处硬写"。真正的护栏是
// repository 包里那个连库的一致性测试: 它断言【本文件每个常量】与
// 【每个 gorm:"column:" tag】都真实存在于 information_schema。
// ⛔ 谁把常量改错、或谁再改一次列名而没同步, 那个测试立刻红。
//
// ⚠️ 所以新增列名常量时【必须】同时保证它在真库里存在 —— 那正是测试要做的事,
// 不需要你手工核对, 但也不要绕过它(比如在查询里重新写回字面量)。
//
// # ⛔ 为什么不用 GORM 的 struct 更新来彻底躲开列名
//
// `Updates(&User{DisplayName: x})` 能让列名完全来自 tag, 看起来更干净 ——
// 但 GORM 的 struct 更新会【跳过零值字段】。于是"把昵称改成空"这种操作
// 会静默地什么都不做。那是把一个会报错的问题换成了一个不报错的问题,
// 方向反了。
const (
	ColUserID                = "id"
	ColUserUsername          = "username"
	ColUserStatus            = "status"
	ColUserPasswordHash      = "password_hash"
	ColUserPasswordChangedAt = "password_changed_at"
	ColUserMustChange        = "must_change"
	ColUserEmail             = "email"
	ColUserEmailVerified     = "email_verified"
	ColUserDisplayName       = "display_name"
	ColUserLastLoginAt       = "last_login_at"
	ColUserLastLoginIP       = "last_login_ip"

	ColUserKind                  = "kind"
	ColUserInternalID            = "internal_id"
	ColUserUpstreamEmail         = "upstream_email"
	ColUserUpstreamEmailVerified = "upstream_email_verified"
	ColUserAvatarURL             = "avatar_url"
)

// UserColumns 供一致性测试穷举。
//
// ⚠️ 新增常量要加进来 —— 漏加不会报错, 只会让那一个常量【不被检查】。
// ⛔ 这与 localauth.AllEventKinds 是同一种"清单副本"风险,
// 缓解手段也一样: 测试里另有一道网(核对 gorm tag), 两道各自独立。
func UserColumns() []string {
	return []string{
		ColUserID, ColUserUsername, ColUserStatus,
		ColUserPasswordHash, ColUserPasswordChangedAt, ColUserMustChange,
		ColUserEmail, ColUserEmailVerified, ColUserDisplayName,
		ColUserLastLoginAt, ColUserLastLoginIP,
		ColUserKind, ColUserInternalID,
		ColUserUpstreamEmail, ColUserUpstreamEmailVerified, ColUserAvatarURL,
	}
}
