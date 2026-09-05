package model

import "github.com/bukahou/geass-v3/pkg/binuuid"

import "time"

// Session 对应 DB 表 geass_v2.user_sessions。
//
// 关键设计:
//   - session_token: 当前 access_token (反范式, 便于审计哪个 token 在哪个 session)
//   - refresh_token: 长期凭证 (UUID/base64), 用于 Refresh 续期, 不暴露 proto
//   - is_valid: Logout / RevokeSession 时改为 false (软删除, 保留审计)
//   - expires_at: refresh_token 的过期时间
type Session struct {
	ID           int64      `gorm:"column:id;primaryKey"`
	UserID       binuuid.ID `gorm:"column:user_id"`
	SessionToken string     `gorm:"column:session_token"` // access_token (审计用, 可空)
	RefreshToken string     `gorm:"column:refresh_token"` // 长期凭证
	DeviceInfo   string     `gorm:"column:device_info"`
	IPAddress    string     `gorm:"column:ip_address"`
	UserAgent    string     `gorm:"column:user_agent"`
	ExpiresAt    time.Time  `gorm:"column:expires_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;autoCreateTime"`
	LastActiveAt time.Time  `gorm:"column:last_active_at;autoUpdateTime"`
	IsValid      bool       `gorm:"column:is_valid"`
}

func (Session) TableName() string { return "user_sessions" }
