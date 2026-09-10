// Package uraanime 实现里番资源的三层架构。
//
// 业务名: lifan (转码脚本/HDD 目录), uraanime (Go 包), ura_anime (DB 表)。
// 资源特性: 单集型 (跟 av 同, 用 BuildSingleEpisodeURL), 但有 series / studio 字段。
package uraanime

import "time"

// UraAnime 对应表 geass_v2.ura_anime, 里番作品元数据。
//
// 跟 av 的差异:
//   - 无 code (番号) / actress / maker 字段
//   - 有 series (所属系列) / studio (制作公司) / episodes 字段
//   - 虽有 episodes 字段, 但 process-lifan.sh 仍是 single 模式 (URL 1 个)
type UraAnime struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// 日文标题 (必填, 里番一般以日文为正名)。
	TitleJP string `gorm:"column:title_jp"`

	Description string `gorm:"column:description"`
	CoverURL    string `gorm:"column:cover_url"`

	// 单集型 URL 拼接源 (内部用, 不暴露)。
	MediaFolder string `gorm:"column:media_folder"`
	MediaFormat string `gorm:"column:media_format"`

	// Series 是所属系列 (例: "茜ハ摘マレ染メラレル"), 同系列作品聚合用。
	Series string `gorm:"column:series"`

	Studio string `gorm:"column:studio"`

	ReleaseDate time.Time `gorm:"column:release_date"`

	// Episodes 字段保留 (DB 默认 1), 但实际转码脚本 single 模式 URL 仍 1 个。
	Episodes int32 `gorm:"column:episodes"`

	Duration int32 `gorm:"column:duration"`

	ViewCount     int64 `gorm:"column:view_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定 DB 表名 (注意 Go 包名 uraanime, DB 表名 ura_anime)。
func (UraAnime) TableName() string { return "ura_anime" }

type OrderField string

const (
	OrderByFavoriteCount OrderField = "favorite_count"
	OrderByViewCount     OrderField = "view_count"
	OrderByReleaseDate   OrderField = "release_date"
	// OrderByCreatedAt 最新入库 —— ⛔ 不是 release_date (那是"最新发布")。
	// ⚠️ 实际排序带第二键 id DESC, 见 repository 的 stableOrder。
	OrderByCreatedAt OrderField = "created_at"
)
