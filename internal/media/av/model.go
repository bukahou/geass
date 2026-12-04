// Package av 实现成人向影片资源的三层架构 (model / repository / service)。
//
// 主表 av (无子表) + 关联表 av_tags + 共享 tags 表。
// 资源特性: 单集型 (process-video.sh 用 encode_single, URL 无 NN 子目录),
// 业务唯一键 = code (番号, UNIQUE)。
package av

import "time"

// AV 对应表 geass_v2.av, 是成人向影片元数据。
//
// 跟 anime/drama 的关键差异:
//   - 业务唯一键 = code (UNIQUE 索引, 主要查询入口)
//   - 单集型 (URL 用 BuildSingleEpisodeURL, 无 episode_num)
//   - 独有字段: code / dmm_cid / actress / maker / label / series / duration / stills_count
//   - 无 studio / season / country / rating 字段 (director 自 2026-08-23 起有)
//   - 无子表 (剧照不建表: 只记 stills_count, 路径按约定推导)
type AV struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// 番号 (UNIQUE 业务唯一键, 如 "SSIS-936" / "FSDSS-001")。
	Code string `gorm:"column:code"`

	// DmmCID 是 DMM Content ID (如 "ebwh00052"), UNIQUE 外部稳定键。
	// 仅作图片 URL 构造参数与入库去重辅助, 不出 proto 契约。
	DmmCID string `gorm:"column:dmm_cid"`

	Title string `gorm:"column:title"`

	// TitleEN 是 r18.dev 的英文标题, 可空。
	TitleEN string `gorm:"column:title_en"`

	// Actress 多人出演时逗号分隔 (业务层不预先 split, 让前端处理或 LIKE 模糊查)。
	Actress string `gorm:"column:actress"`

	// Maker 是制造商 / メーカー (例: S1 / IDEA POCKET / FALENO)。
	Maker string `gorm:"column:maker"`

	// Label 是レーベル, 与 Maker 是两个维度 (1 maker 多 label), 可空。
	Label string `gorm:"column:label"`

	// Series 是シリーズ, 可空。
	Series string `gorm:"column:series"`

	// Director 是監督, 可空。
	Director string `gorm:"column:director"`

	ReleaseDate time.Time `gorm:"column:release_date"`

	// Duration 是时长 (分钟)。
	Duration int32 `gorm:"column:duration"`

	// CoverURL: DB 存相对路径, service 层 enrich 拼 CDN。
	CoverURL string `gorm:"column:cover_url"`

	// MediaFolder: HLS 切片文件夹 (如 "/videos/video_hls/X/season01/"),
	// 单集型: URL = <cdn>/<folder>/index.m3u8 (无 NN 子目录)。
	MediaFolder string `gorm:"column:media_folder"`

	// MediaFormat 取值: "hls" / "mp4" / "mkv". DB 默认 "hls"。
	MediaFormat string `gorm:"column:media_format"`

	// StillsCount 是剧照张数。剧照不建表, 路径按约定 <MediaFolder>stills/jp-{1..N}.jpg 推导,
	// 这条约定只存在于转码脚本 (写) 与 service.stillURLs (读) 两处, 前端永远拿完整 URL。
	StillsCount int32 `gorm:"column:stills_count"`

	// BackdropURL 第一张剧照的完整 URL (卡片的横版图), service 拼好; 不是表里的列。
	BackdropURL string `gorm:"-"`

	// 统计字段 (DB 是 bigint, 跟 drama 的 int 不同, 跟 anime 一致)。
	ViewCount     int64 `gorm:"column:view_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定表名。
func (AV) TableName() string { return "av" }

// OrderField 列表排序字段枚举 (跟 drama 同 3 个值, 无 RATING)。
type OrderField string

const (
	OrderByFavoriteCount OrderField = "favorite_count"
	OrderByViewCount     OrderField = "view_count"
	OrderByReleaseDate   OrderField = "release_date"
	// OrderByCreatedAt 最新入库 —— ⛔ 不是 release_date (那是"最新发布")。
	// ⚠️ 实际排序带第二键 id DESC, 见 repository 的 stableOrder。
	OrderByCreatedAt OrderField = "created_at"
)
