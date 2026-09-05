package model

import "github.com/bukahou/geass-v3/pkg/binuuid"

import "time"

// Setting 对应 DB 表 geass_v2.user_settings。
//
// 关键: user_id 是 UNIQUE, 每用户一行 (一对一关系)。
type Setting struct {
	ID                   int64      `gorm:"column:id;primaryKey"`
	UserID               binuuid.ID `gorm:"column:user_id"` // UNIQUE
	Language             string     `gorm:"column:language"`
	Theme                string     `gorm:"column:theme"` // light/dark/system
	Autoplay             bool       `gorm:"column:autoplay"`
	DefaultQuality       string     `gorm:"column:default_quality"`
	VolumeLevel          int32      `gorm:"column:volume_level"`
	PlaybackSpeed        float64    `gorm:"column:playback_speed"`
	ShowSubtitles        bool       `gorm:"column:show_subtitles"`
	SubtitleLanguage     string     `gorm:"column:subtitle_language"`
	NotificationsEnabled bool       `gorm:"column:notifications_enabled"`
	CreatedAt            time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt            time.Time  `gorm:"column:updated_at;autoUpdateTime"`
}

func (Setting) TableName() string { return "user_settings" }

// DefaultSetting 返回新用户的默认设置 (跟 DB DEFAULT 一致)。
// 当 GetSettings 查不到用户偏好时返回此默认值, 不强制插入 DB (lazy create)。
func DefaultSetting(userID binuuid.ID) *Setting {
	return &Setting{
		UserID:               userID,
		Language:             "zh",
		Theme:                "system",
		Autoplay:             true,
		DefaultQuality:       "auto",
		VolumeLevel:          80,
		PlaybackSpeed:        1.0,
		ShowSubtitles:        true,
		SubtitleLanguage:     "zh",
		NotificationsEnabled: true,
	}
}
