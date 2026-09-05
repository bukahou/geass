package model

import (
	"time"

	"github.com/bukahou/geass-v3/pkg/binuuid"
)

// User 对应 geass.users（2026-09-05 重建，见 cross-exam §22.2）。
//
// # 与旧表的三处结构性差异
//
//	① id 从自增 int 改为 BINARY(16) 的 UUIDv7 —— 用户理由「tidb 跳号严重」
//	② ⛔ 没有 role 列 —— 权限全部在 user_permissions（§22.4）
//	③ password_hash 可为 NULL —— NULL 表示纯 OIDC 账号
//
// # ⛔ 不再有 auth_type 列
//
// 旧表用 auth_type 显式区分 password/federated。新模型用
// `password_hash IS NULL` 表达同一件事 —— 因为它不是「另一个字段的副作用」，
// 它就是那个事实本身：没有口令哈希的账号，定义上就做不了任何口令操作。
// 两个字段各存一半的真相，才是会漂移的那种设计。
type User struct {
	ID       binuuid.ID `gorm:"column:id;primaryKey"`
	Username string     `gorm:"column:username"`
	Status   Status     `gorm:"column:status"`

	// PasswordHash 为 nil 表示【纯 OIDC 账号】。
	//
	// ⚠️ 必须是 *string 而不是 string —— 空串与 NULL 在这里语义不同：
	// 写 "" 进去会让一个 OIDC 账号看起来「有一个空口令」，
	// 而 localauth.Verifier 对非法 hash 的处置（代换 dummy 跑满等量运算）
	// 依赖的正是「读出来是什么」。别让存储层制造一个假的空口令。
	PasswordHash      *string    `gorm:"column:password_hash"`
	PasswordChangedAt *time.Time `gorm:"column:password_changed_at"`

	// Email 用户【向 geass 证明过】的联系方式（注册时验过码）。
	//
	// ⚠️ 同样用 *string：将来若给它加唯一索引，多个账号的 "" 会互撞，
	// 而 NULL 天然豁免唯一约束。
	Email         *string `gorm:"column:email"`
	EmailVerified bool    `gorm:"column:email_verified"`
	// UpstreamEmail 上游 IdP 声称的邮箱，仅供展示与发信。
	//
	// ⛔ 绝不可用于任何认证决策 —— 不得用于密码找回、身份验证、按邮箱匹配账号。
	// 违反的后果：攻击者在邮箱验证宽松的上游注册并填入受害者邮箱，即可通过
	// 「找回密码」拿到受害者【密码账号】的重置链接，不认亲的隔离被整个抹掉。
	UpstreamEmail string `gorm:"column:upstream_email"`

	// 以下是展示性字段，空串与 NULL 无语义差别，故用 string。
	DisplayName string `gorm:"column:display_name"`
	AvatarURL   string `gorm:"column:avatar_url"`
	Locale      string `gorm:"column:locale"`

	LastLoginAt *time.Time `gorm:"column:last_login_at"`
	// LastLoginIP 是【解析后的可信 IP】（CF-Connecting-IP）。
	// ⛔ 不是 X-Forwarded-For 整条链 —— 那是客户端可伪造的。
	LastLoginIP []byte `gorm:"column:last_login_ip"`

	DeletedAt *time.Time `gorm:"column:deleted_at"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

func (User) TableName() string { return "users" }

// IsOIDCOnly 报告这是不是一个纯第三方账号。
//
// 它【不可】做任何口令相关操作：不能设置密码、不能找回密码。
// （用户 2026-09-05：「oidc登录不需要找回，修改密码等功能」）
func (u *User) IsOIDCOnly() bool { return u.PasswordHash == nil }

// HashOrEmpty 返回口令哈希，OIDC 账号返回空串。
//
// ⚠️ 空串交给 localauth.Verifier 是【安全的且是刻意的】：
// 它对非法 hash 会代换 dummy 跑满等量运算并返回 false，
// 所以 OIDC 账号走密码登录既不会 500，也不会因为返回得快而被识别出来。
func (u *User) HashOrEmpty() string {
	if u.PasswordHash == nil {
		return ""
	}
	return *u.PasswordHash
}

// EmailOrEmpty 返回已验证邮箱，无则空串。
func (u *User) EmailOrEmpty() string {
	if u.Email == nil {
		return ""
	}
	return *u.Email
}

// ============ 账号状态 ============

// Status 是账号状态。
//
// ⭐⭐ 零值刻意是 StatusInactive 而不是 StatusActive。
//
// # 理由（⚠️ 这是理由不是结论 —— 结论会被推翻，理由不会）
//
// 「默认值恰好等于放行」是一类反复出现的失效形状，不是一条孤立规则。
// 本仓在批次一踩过同形的一次：登录守卫在用户不存在时把 hash 换成 dummy，
// 然后【照常返回比对结果】—— 于是「代换过」这个默认路径通向了放行，
// 拿 dummy 明文当口令即可登入任何不存在的用户名。
//
// 同一形状在这里的表现是：一个漏赋值的 User{} 若 Status 零值等于 active，
// 它就是一个【可登录的账号】。而漏赋值不会报错，也不会有任何症状。
//
// ⛔ 谁要把 0 改成 active，必须先说明上面这条为什么不再适用。
type Status int8

const (
	// StatusInactive 未激活 —— ⭐ 刻意占据零值位。
	StatusInactive Status = 0
	StatusActive   Status = 1
	StatusBanned   Status = 2
)

// CanLogin 报告该状态是否允许登录。
//
// ⚠️ 白名单而非黑名单：⛔ 不要写成 `s != StatusBanned`。
// 那样将来新增任何状态都会【默认可登录】—— 又一次「默认值等于放行」。
func (s Status) CanLogin() bool { return s == StatusActive }

func (s Status) String() string {
	switch s {
	case StatusActive:
		return "active"
	case StatusInactive:
		return "inactive"
	case StatusBanned:
		return "banned"
	default:
		return "unknown"
	}
}

// ParseStatus 把对外的字符串解析成 Status（admin 接口用）。
func ParseStatus(s string) (Status, bool) {
	switch s {
	case "active":
		return StatusActive, true
	case "inactive":
		return StatusInactive, true
	case "banned":
		return StatusBanned, true
	default:
		return StatusInactive, false
	}
}
