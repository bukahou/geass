package model

import "time"

// User 对应 DB 表 geass_v2.users (13 字段, 含 Java 旧版"僵尸字段")。
type User struct {
	ID            int64     `gorm:"column:id;primaryKey"`
	Username      string    `gorm:"column:username"`
	Password      string    `gorm:"column:password"` // BCrypt 哈希, 不暴露 proto
	Name          string    `gorm:"column:name"`
	Email         string    `gorm:"column:email"`
	AvatarURL     string    `gorm:"column:avatar_url"`
	Avatar        string    `gorm:"column:avatar"` // Java 历史字段, 暂保留
	Status        string    `gorm:"column:status"` // active / inactive / banned
	LastLoginAt   *time.Time `gorm:"column:last_login_at"` // nullable: 新注册用户为 NULL
	LoginCount    int32     `gorm:"column:login_count"`
	EmailVerified bool      `gorm:"column:email_verified"`
	Role          int32     `gorm:"column:role"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

func (User) TableName() string { return "users" }

// User 状态常量。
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

// AdminRoleThreshold role >= 该值视为 admin。
const AdminRoleThreshold int32 = 9

// IsAdmin 判断 role 是否为 admin。
func IsAdmin(role int32) bool {
	return role >= AdminRoleThreshold
}
