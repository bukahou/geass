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
	"slices"
	"time"

	"github.com/bukahou/geass/internal/mediatype"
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
	ID        int64      `gorm:"column:id;primaryKey"`
	UserID    binuuid.ID `gorm:"column:user_id"`
	Name      string     `gorm:"column:name"`
	Kind      string     `gorm:"column:kind"`
	AutoKey   *string    `gorm:"column:auto_key"`
	CreatedAt time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time  `gorm:"column:updated_at;autoUpdateTime"`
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

// validMediaTypes 能进片单的类型。比收藏与历史多一个专辑: 专辑的单子是歌单 (见 DomainOf)。
//
//mediatype:except song -- 片单收专辑, 不收单曲
var validMediaTypes = map[string]bool{
	mediatype.Anime:    true,
	mediatype.Drama:    true,
	mediatype.Movie:    true,
	mediatype.Album:    true,
	mediatype.AV:       true,
	mediatype.UraAnime: true,
	mediatype.Threed:   true,
	mediatype.Clip:     true,
	mediatype.Voice:    true,
}

// IsValidMediaType 检查 mediaType 是否在白名单。
func IsValidMediaType(mt string) bool { return validMediaTypes[mt] }

// 追番只对【会出新一集】的资源有意义 —— 动画、剧集。
//   - 电影、专辑、音声 (每集是独立的一部) 没有"下一集"可追
//   - 私密类型只收藏不追: 里番一卷一部、短剧几乎全是单集、3D 只有极少数多集, 没有可提醒的「新一集」
//
// ⚠️ 挡在这里而不是让它写进去: 追一部电影之后, 案头的"更新了"永远不会
// 为它出现任何东西 —— 那是一个静默失效的按钮, 比报错难查得多。
// ⭐ 列表 (在追 / 更新了 / 内置「在追」片单) 也按这一条过滤: 规则收紧前写进去的记录不再出现,
// 否则作品页不给「在追」按钮 (canFollow=false), 它们会一直挂在清单里、在作品页上取消不掉。
//
//mediatype:except movie album song av ura_anime threed clip voice -- 没有可提醒的「新一集」
var followableTypes = map[string]bool{
	mediatype.Anime: true,
	mediatype.Drama: true,
}

// IsFollowable 报告某类型能否被"追"。
func IsFollowable(mt string) bool { return followableTypes[mt] }

// followableOf 类型集合里可追的那些 (顺序不变); types 为空 (= 不按类型过滤) 时给全部可追类型 (按名字排序)。
func followableOf(types []string) []string {
	if len(types) == 0 {
		out := make([]string, 0, len(followableTypes))
		for t := range followableTypes {
			out = append(out, t)
		}
		slices.Sort(out)
		return out
	}
	out := make([]string, 0, len(types))
	for _, t := range types {
		if IsFollowable(t) {
			out = append(out, t)
		}
	}
	return out
}

// 片单的两个域 —— 歌单在音乐 tab, 片单在片库 tab, 是两个页面。
const (
	DomainVideo = "video"
	DomainMusic = "music"
)

// DomainOf 判断某媒体类型属于哪个域。
func DomainOf(mt string) string {
	if mt == mediatype.Album {
		return DomainMusic
	}
	return DomainVideo
}

// 内置 auto 片单的 key 与【固定负 id】。
//
// ⚠️ auto 片单的成员是【算出来的】(转调 favorite / follows), 不存在
// collection_items 里 ⇒ ⛔ 不能增删成员, 不能改名, 不能删除。
//
// # ⭐⭐ 为什么给它们负 id, 而不是 0
//
// 2026-09-08 iOS 评审打出来的缺陷: 原本两个内置片单的 id 都是 0, 于是
//
//	① GET /me/collections/0 在契约上非法 (id 的 minimum 是 1) ⇒ 内置片单【点不开】
//	② 两条记录【id 相同】⇒ 任何按 id 建索引的客户端都会丢项或错乱
//	   (SwiftUI 的 ForEach(id:) 会直接报 "ID 0 occurs multiple times")
//
// ⛔ 当时我的处理是在契约里写"客户端按 autoKey 定位, 不要按 id" ——
// 那是拿一句客户端须知去盖住一个【数据模型缺陷】: id 不唯一。
// 客户端换一个 (web / 第三方) 就会再踩一次。
//
// ⭐ 负 id 让 id 重新成为真正的唯一地址: 自增主键从 1 开始, 永远不会撞上负数;
// 客户端零特判, 也不需要那张 autoKey → 端点 的映射表。
const (
	AutoFavorites = "favorites"
	AutoFollowing = "following"

	// AutoIDFavorites / AutoIDFollowing 是内置片单的固定 id。
	// ⛔ 值一旦发布就不能改 —— 客户端可能把它存进了本地状态。
	AutoIDFavorites int64 = -1
	AutoIDFollowing int64 = -2
)

// AutoKeyByID 把内置片单的负 id 翻回 key。返回空串表示不是内置片单。
func AutoKeyByID(id int64) string {
	switch id {
	case AutoIDFavorites:
		return AutoFavorites
	case AutoIDFollowing:
		return AutoFollowing
	}
	return ""
}

// MaxNameLen 片单名上限。
const MaxNameLen = 64
