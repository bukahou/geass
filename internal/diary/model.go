// Package diary 实现用户日记的三层架构 (repository → service → api)。
//
// # ⭐ 与 history / favorite 的关系
//
// 三者同属 L2 个人层, 结构对称 (同一套 metadata 取 user_id、同一套 mediaType
// 白名单、同一个 mediaclient 做 enrich)。差异只有一处但很关键:
//
//	history / favorite  记录的是【用户与作品的关系】—— 必须有作品
//	diary               记录的是【用户自己的内容】—— 作品是可选的
//
// ⛔ 所以它不能塞进 history: "今天什么都没看但想写点什么"必须写得下,
// 而 history 的每一行都以 media_id 为主键组成部分。
package diary

import (
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
)

// Diary 对应 DB 表 diaries。
//
// ⚠️ 字段与 DB 显式对齐 (gorm:"column:..."), ⛔ 永不调用 AutoMigrate ——
// schema 的真理源是 TiDB, 见 schema.sql。
type Diary struct {
	ID     int64      `gorm:"column:id;primaryKey"`
	UserID binuuid.ID `gorm:"column:user_id"`
	// EntryDate 归属日期 "2006-01-02"。
	// ⚠️ 存成字符串而不是 time.Time: 它是【日期】不是时刻。
	// 用 time.Time 会带上一个 00:00:00 的时刻, 再经过时区换算就会跳日 ——
	// 而"这条写在哪一天"必须稳定。
	EntryDate string `gorm:"column:entry_date"`
	Content   string `gorm:"column:content"`
	// Mood 1-5; NULL = 没标。
	// ⚠️ 用指针而不是 int: 0 与"没标"必须分得开, 而 DB 里存的是 NULL。
	Mood      *int8      `gorm:"column:mood"`
	MediaType *string    `gorm:"column:media_type"`
	MediaID   *int64     `gorm:"column:media_id"`
	CreatedAt time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time  `gorm:"column:updated_at;autoUpdateTime"`
	DeletedAt *time.Time `gorm:"column:deleted_at"`
}

// TableName 显式指定 DB 表名。
func (Diary) TableName() string { return "diaries" }

// MediaType 白名单 —— 与 favorite / history 同一套 (DB enum 也同一套)。
//
// ⚠️ 这是本仓第三处同样的清单。⛔ 三处不一致的症状是"某个类型在收藏里能关联、
// 在日记里不能", 而没有任何报错。改一处必须三处一起改。
var validMediaTypes = map[string]bool{
	"anime": true, "av": true, "ura_anime": true, "drama": true,
	"threed": true, "clip": true, "movie": true, "album": true,
}

// IsValidMediaType 检查 mediaType 是否在白名单。
func IsValidMediaType(mt string) bool { return validMediaTypes[mt] }

// 正文与心情的边界。
const (
	// MaxContentLen 正文上限 (字符数)。
	// ⚠️ 有上限是因为它直接进 TEXT 列且没有别的把关 ——
	// 一个没有上限的写接口就是一个人人可用的存储填充器。
	MaxContentLen = 10000
	MoodMin       = 1
	MoodMax       = 5
)
