package model

import "github.com/bukahou/geass-v3/pkg/binuuid"

import "time"

// LoginRecord 对应 DB 表 geass_v2.user_logins。
//
// Java 旧版每次 Login 都 insert 一行 (含成功/失败), 表已有 ~390000+ 历史记录。
type LoginRecord struct {
	ID            int64      `gorm:"column:id;primaryKey"`
	UserID        binuuid.ID `gorm:"column:user_id"`
	LoginTime     time.Time  `gorm:"column:login_time;autoCreateTime"`
	LogoutTime    *time.Time `gorm:"column:logout_time"` // nullable, Logout 时更新
	IPAddress     string     `gorm:"column:ip_address"`  // 可能含双 IP (跟 Java 一致)
	DeviceInfo    string     `gorm:"column:device_info"`
	LoginStatus   string     `gorm:"column:login_status"` // "成功" / "失败"
	FailureReason string     `gorm:"column:failure_reason"`
}

func (LoginRecord) TableName() string { return "user_logins" }

// 登录状态常量 (跟 Java 旧版"成功"/"失败"字符串一致)。
const (
	LoginStatusSuccess = "成功"
	LoginStatusFailed  = "失败"
)
