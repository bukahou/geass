// Package clip 实现网络成人短剧 (含麻豆系列 + 网友自制) 资源的三层架构。
//
// 资源特性 (threed 骨架 + actors 维度):
//   - 多集型 URL: 永远 BuildMultiEpisodeURL (process-clip.sh 永远嵌 <NN>/, 1 集也是 01/index.m3u8)
//   - 元数据全可选: 只 title + media_folder 必填 (maker/actors/description/release_date 可空)
//   - maker 空 → is_amateur (网友自制, 跟 threed 的 studio 同构)
//   - actors 逗号分隔多演员: 检索走 FIND_IN_SET 精确, used-actors 后端 split 去重
package clip

import "time"

// Clip 对应表 geass_v2.clip, 网络成人短剧元数据。
type Clip struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// Title 是唯一必填业务字段。
	Title string `gorm:"column:title"`

	Description string `gorm:"column:description"`
	CoverURL    string `gorm:"column:cover_url"`

	// 多集型 URL 拼接源 (内部用, 不暴露; proto reserved 5,6)。
	MediaFolder string `gorm:"column:media_folder"`
	MediaFormat string `gorm:"column:media_format"`

	// Maker 厂牌 (麻豆/蜜桃/天美); 空 = 网友自制 (隐式区分正规作品 vs 自制)。
	Maker string `gorm:"column:maker"`

	// Actors 演员, 多人逗号分隔 (可空)。检索走 FIND_IN_SET 精确 token 匹配。
	Actors string `gorm:"column:actors"`

	// TotalEpisodes 集数: 0=未知(DB NULL), 1=单集, >1=多集。
	// 注: clip 永远多集嵌套结构, URL 不按此切换 (恒 BuildMultiEpisodeURL)。
	TotalEpisodes int32 `gorm:"column:total_episodes"`

	ReleaseDate time.Time `gorm:"column:release_date"`

	ViewCount     int64 `gorm:"column:view_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定 DB 表名。
func (Clip) TableName() string { return "clip" }

type OrderField string

const (
	OrderByFavoriteCount OrderField = "favorite_count"
	OrderByViewCount     OrderField = "view_count"
	OrderByReleaseDate   OrderField = "release_date"
	// OrderByCreatedAt 最新入库 —— ⛔ 不是 release_date (那是"最新发布")。
	// ⚠️ 实际排序带第二键 id DESC, 见 repository 的 stableOrder。
	OrderByCreatedAt OrderField = "created_at"
)
