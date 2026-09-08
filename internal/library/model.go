// Package library 实现"用户 × 内容的【组织关系】"—— 追番与片单。
//
// # ⭐ 与 favorite / history 的边界
//
//	favorite  单一标记  "我喜欢这个"
//	history   行为记录  "我看过、看到哪"
//	library   组织关系  "我在追" / "我把它归到哪个单子里"
//
// ⛔ 塞进 favorite 的话它会从 6 个 RPC 一张表变成 20+ RPC 四张表,
// 且"收藏"要降级成它自己的一个片单 —— 一个名不副实的桶。
package library

import (
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
)

// Follow 对应 DB 表 follows。
type Follow struct {
	UserID    binuuid.ID `gorm:"column:user_id;primaryKey"`
	MediaType string     `gorm:"column:media_type;primaryKey"`
	MediaID   int64      `gorm:"column:media_id;primaryKey"`
	Since     time.Time  `gorm:"column:since;autoCreateTime"`
}

// TableName 显式指定表名。
func (Follow) TableName() string { return "follows" }

// Collection 对应 DB 表 collections。
type Collection struct {
	ID          int64      `gorm:"column:id;primaryKey"`
	UserID      binuuid.ID `gorm:"column:user_id"`
	Name        string     `gorm:"column:name"`
	Kind        string     `gorm:"column:kind"`
	AutoKey     *string    `gorm:"column:auto_key"`
	IsShareable bool       `gorm:"column:is_shareable"`
	ShareToken  *string    `gorm:"column:share_token"`
	CreatedAt   time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt   time.Time  `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定表名。
func (Collection) TableName() string { return "collections" }

// CollectionItem 对应 DB 表 collection_items。
type CollectionItem struct {
	CollectionID int64     `gorm:"column:collection_id;primaryKey"`
	MediaType    string    `gorm:"column:media_type;primaryKey"`
	MediaID      int64     `gorm:"column:media_id;primaryKey"`
	AddedAt      time.Time `gorm:"column:added_at;autoCreateTime"`
}

// TableName 显式指定表名。
func (CollectionItem) TableName() string { return "collection_items" }

// 片单种类。
const (
	KindManual = "manual"
	KindAuto   = "auto"
)

// MediaType 白名单 —— 与 favorite / history / diary 同一套取值。
//
// ⚠️ 本仓第四处同样的清单。⛔ 不一致的症状是"某个类型在收藏里能加、在片单里不能",
// 且没有任何报错。这也是本服务的 DB 列用 varchar 而不是 ENUM 的原因:
// 再复制三份 ENUM 就意味着加一个媒体类型要改五处 DDL, 而白名单只有一处。
var validMediaTypes = map[string]bool{
	"anime": true, "av": true, "ura_anime": true, "drama": true,
	"threed": true, "clip": true, "movie": true, "album": true,
}

// IsValidMediaType 检查 mediaType 是否在白名单。
func IsValidMediaType(mt string) bool { return validMediaTypes[mt] }

// 追番只对【多集资源】有意义 —— 电影、专辑没有"下一集"可追。
//
// ⚠️ 挡在这里而不是让它写进去: 追一部电影之后, 案头的"更新了"永远不会
// 为它出现任何东西 —— 那是一个静默失效的按钮, 比报错难查得多。
var followableTypes = map[string]bool{
	"anime": true, "drama": true, "ura_anime": true, "threed": true, "clip": true,
}

// IsFollowable 报告某类型能否被"追"。
func IsFollowable(mt string) bool { return followableTypes[mt] }

// 片单的两个域 —— 歌单在音乐 tab, 片单在片库 tab, 是两个页面。
const (
	DomainVideo = "video"
	DomainMusic = "music"
)

// DomainOf 判断某媒体类型属于哪个域。
func DomainOf(mt string) string {
	if mt == "album" {
		return DomainMusic
	}
	return DomainVideo
}

// 内置 auto 片单的 key。
//
// ⚠️ auto 片单的成员是【算出来的】(转调 favorite / follows / history),
// 不存在 collection_items 里 ⇒ ⛔ 不能增删成员, 不能改名, 不能删除。
const (
	AutoFavorites = "favorites"
	AutoFollowing = "following"
)

// MaxNameLen 片单名上限。
const MaxNameLen = 64
