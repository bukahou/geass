// Package threed 实现 3D CG 视频资源的三层架构。
//
// 资源特性 (混血):
//   - 多集型 URL (像 anime, BuildMultiEpisodeURL), 详情返回分集 URL 列表
//   - 元数据全可选 (像 lifan): 只 title + media_folder 必填
//   - 永远多集嵌套结构 (跟 anime 同模式): 转码脚本永远嵌 <NN>/, 1 集也是 01/index.m3u8
//   - source = manual → is_amateur (网友自制); ⚠️ 2026-10-05 起网友作品的 studio 也写作者名, ⛔ 不再按 studio 空判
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

	// Studio 社团 / 作者。⚠️ 2026-10-05 起网友作品也填作者名 ⇒ 是否网友作品看 Source, ⛔ 不看 studio 空不空。
	Studio string `gorm:"column:studio"`

	// Source 作品来源: fanza_doujin (日本社团作品) / manual (网友作品)。
	Source string `gorm:"column:source"`

	// Series 所属系列; Volume 卷号 (前編=1 後編=2)。
	// ⚠️ Volume 不是集数, ⛔ 不要拿它顶 TotalEpisodes。NULL → 0。
	Series string `gorm:"column:series"`
	Volume int32  `gorm:"column:volume"`

	// StillsCount 剧照张数。剧照不建表, 路径按约定 <MediaFolder>stills/jp-{1..N}.jpg 推导 (与 av / 里番同约定)。
	// NULL / 0 = 无剧照。
	StillsCount int32 `gorm:"column:stills_count"`

	// BackdropURL 第一张剧照的完整 URL (卡片的横版图), service 拼好; 不是表里的列。
	BackdropURL string `gorm:"-"`

	// FANZA 同人的商品号 / 社团 id / 系列 id —— 入库与对账用, ⛔ 不出 API。
	// ⚠️ DMMCid 非唯一: 一个商品可对应多行 (分段 / 前後編)。
	DMMCid      string `gorm:"column:dmm_cid"`
	DMMMakerID  string `gorm:"column:dmm_maker_id"`
	DMMSeriesID string `gorm:"column:dmm_series_id"`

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
