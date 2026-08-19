package model

import "time"

// User 对应 DB 表 geass_v2.users (13 字段, 含 Java 旧版"僵尸字段")。
type User struct {
	ID       int64  `gorm:"column:id;primaryKey"`
	Username string `gorm:"column:username"`
	Password string `gorm:"column:password"` // BCrypt 哈希, 不暴露 proto
	Name     string `gorm:"column:name"`
	// Email 用户【向 geass 证明过】的联系方式 (注册时验过码)。
	//
	// 第三方账号为 NULL —— 唯一索引 uk_email 豁免 NULL, 所以多个第三方账号
	// 不会互相撞。这也是拆出 UpstreamEmail 之后才能安全给本列加唯一约束的原因。
	Email string `gorm:"column:email"`
	// UpstreamEmail 上游 IdP 声称的邮箱, 仅供展示与发信。
	//
	// ⚠️ 绝不可用于任何认证决策 —— 不得用于密码找回、身份验证、按邮箱匹配账号。
	// 违反的后果: 攻击者在邮箱验证宽松的上游注册并填入受害者邮箱, 即可通过
	// "找回密码"拿到受害者【密码账号】的重置链接, 不认亲的隔离被整个抹掉。
	UpstreamEmail string `gorm:"column:upstream_email"`
	// AuthType 账号类型。显式一列而非靠 password <> "" 推断 ——
	// 那是用一个字段的副作用表达另一个语义, 读代码的人要先推理才懂。
	AuthType      string     `gorm:"column:auth_type"`
	AvatarURL     string     `gorm:"column:avatar_url"`
	Avatar        string     `gorm:"column:avatar"`        // Java 历史字段, 暂保留
	Status        string     `gorm:"column:status"`        // active / inactive / banned
	LastLoginAt   *time.Time `gorm:"column:last_login_at"` // nullable: 新注册用户为 NULL
	LoginCount    int32      `gorm:"column:login_count"`
	EmailVerified bool       `gorm:"column:email_verified"`
	Role          int32      `gorm:"column:role"`
	CreatedAt     time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt     time.Time  `gorm:"column:updated_at;autoUpdateTime"`
}

func (User) TableName() string { return "users" }

// User 状态常量。
// 账号类型。
const (
	// AuthTypePassword 本地密码账号。
	AuthTypePassword = "password"
	// AuthTypeFederated 第三方账号: 无密码, 【不可做任何密码相关操作】——
	// 不能设置密码、不能找回密码、不能改邮箱。它永远只有一条入口。
	AuthTypeFederated = "federated"
)

const (
	StatusActive   = "active"
	StatusInactive = "inactive"
	StatusBanned   = "banned"
)

// IsValidStatus 检查 status 是否合法 (用于 BanUser admin 接口校验)。
func IsValidStatus(s string) bool {
	switch s {
	case StatusActive, StatusInactive, StatusBanned:
		return true
	default:
		return false
	}
}

// User 角色档位 (1=普通 / 2=VIP成人解锁 / 3=管理员)。
// 跟网关 RESTMinRole=2 (成人内容门禁) 对齐: role>=2 解锁 av/里番, role>=3 是 admin。
const (
	RoleNormal int32 = 1 // 普通用户
	RoleVIP    int32 = 2 // VIP, 解锁成人内容 (av / 里番)
	RoleAdmin  int32 = 3 // 管理员
)

// AdminRoleThreshold role >= 该值视为 admin。
const AdminRoleThreshold int32 = RoleAdmin

// IsAdmin 判断 role 是否为 admin。
func IsAdmin(role int32) bool {
	return role >= AdminRoleThreshold
}

// IsValidRole 检查 role 是否在合法档位 1~3 内 (用于 UpdateRole admin 接口校验, 防脏数据)。
func IsValidRole(role int32) bool {
	return role >= RoleNormal && role <= RoleAdmin
}
