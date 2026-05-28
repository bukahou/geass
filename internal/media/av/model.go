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
//   - 独有字段: code / actress / maker / duration
//   - 无 director / studio / season / country / rating 字段
//   - 无子表
type AV struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// 番号 (UNIQUE 业务唯一键, 如 "SSIS-936" / "FSDSS-001")。
	Code string `gorm:"column:code"`

	Title string `gorm:"column:title"`

	// Actress 多人出演时逗号分隔 (业务层不预先 split, 让前端处理或 LIKE 模糊查)。
	Actress string `gorm:"column:actress"`

	// Maker 是制造商 / メーカー (例: S1 / IDEA POCKET / FALENO)。
	Maker string `gorm:"column:maker"`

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
)
