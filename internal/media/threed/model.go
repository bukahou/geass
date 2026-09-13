// Package threed 实现 3D CG 视频资源的三层架构。
//
// 资源特性 (混血):
//   - 多集型 URL (像 anime, BuildMultiEpisodeURL), 详情返回分集 URL 列表
//   - 元数据全可选 (像 lifan): 只 title + media_folder 必填
//   - 永远多集嵌套结构 (跟 anime 同模式): 转码脚本永远嵌 <NN>/, 1 集也是 01/index.m3u8
//   - studio 空 → is_amateur (网友自制)
package threed

import "time"

// Threed 对应表 geass_v2.threed, 3D CG 视频元数据。
type Threed struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// Title 是唯一必填业务字段 (无 code / 多语言 title)。
	Title string `gorm:"column:title"`

	Description string `gorm:"column:description"`
	CoverURL    string `gorm:"column:cover_url"`

	// 多集型 URL 拼接源 (内部用, 不暴露; proto reserved 5,6)。
	MediaFolder string `gorm:"column:media_folder"`
	MediaFormat string `gorm:"column:media_format"`

	// Studio 制作方; 空 = 网友自制 (隐式区分正规作品 vs 自制)。
	Studio string `gorm:"column:studio"`

	// TotalEpisodes 集数: 0=未知(DB NULL), 1=单集, >1=多集。决定单/多集 URL。
	TotalEpisodes int32 `gorm:"column:total_episodes"`

	ReleaseDate time.Time `gorm:"column:release_date"`

	ViewCount     int64 `gorm:"column:view_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定 DB 表名。
func (Threed) TableName() string { return "threed" }

type OrderField string

const (
	OrderByFavoriteCount OrderField = "favorite_count"
	OrderByViewCount     OrderField = "view_count"
	OrderByReleaseDate   OrderField = "release_date"
	// OrderByCreatedAt 最新入库 —— ⛔ 不是 release_date (那是"最新发布")。
	// ⚠️ 实际排序带第二键 id DESC, 见 repository 的 stableOrder。
	OrderByCreatedAt OrderField = "created_at"
)
