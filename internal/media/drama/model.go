// Package drama 实现电视剧资源的三层架构 (model / repository / service)。
//
// 主表 drama (无子表, 跟 anime 有 anime_episodes 不同) + 关联表 drama_tags + 共享 tags 表。
// 资源特性: 国际电视剧 (TV / Web / Movie), country 字段区分国家 (CN/JP/KR/US 等)。
// 跟 anime 一样是"多集型" (HLS 路径 <folder>/<NN>/index.m3u8), 即使 total_episodes=1 也用 Multi 模式。
package drama

import "time"

// Drama 对应表 geass_v2.drama, 是一部电视剧的元数据。
//
// 跟 anime.Anime 的关键差异 (schema.sql 有完整对比):
//   - 标题: title_cn + title_original (跨语言, 不限定日/英)
//   - 类型: drama_type (TV / Web / Movie), 跟 anime_type 不同
//   - 国家: country (CN/JP/KR/US/UK/TW/HK 等), drama 独有
//   - 无 studio / director / season / rating 字段
//   - 无 drama_episodes 子表 (集数 URL 由 service 按 total_episodes 动态生成)
//
// 该 struct 同时承担 DB model 和 service 返回视图两种角色 (CoverURL 在
// service.enrichCoverURL 后会被替换为含 CDN 域名的完整 URL)。
type Drama struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// 中文名 (必填, drama 必须有 title_cn)。
	TitleCN string `gorm:"column:title_cn"`

	// 原名 (跨语言, 可空), 不像 anime 强制 title_jp + title_en 两个字段。
	// 业务约定: 海外剧填外语原名, 国产剧可空。
	TitleOriginal string `gorm:"column:title_original"`

	Description string `gorm:"column:description"`

	// CoverURL: DB 存相对路径 (如 "drama/X/cover.jpg"),
	// service 层 enrich 时拼接 CDN base URL。
	CoverURL string `gorm:"column:cover_url"`

	// MediaFolder: HLS 切片文件夹前缀 (如 "/videos/drama_hls/X/season01/"),
	// 配合 episode 序号推导出每集 URL (跟 anime 同模式, 用 BuildMultiEpisodeURL)。
	MediaFolder string `gorm:"column:media_folder"`

	// MediaFormat 取值: "hls" / "mp4". DB 默认 "hls"。
	MediaFormat string `gorm:"column:media_format"`

	// DramaType 取值: "TV" / "Web" / "Movie". DB 默认 "TV"。
	DramaType string `gorm:"column:drama_type"`

	// Country 取值: "CN" / "JP" / "KR" / "US" / "UK" / "TW" / "HK" / 等。
	// drama 独有字段 (anime 无), DB 默认 "CN"。
	Country string `gorm:"column:country"`

	TotalEpisodes int32 `gorm:"column:total_episodes"`
	IsCompleted   bool  `gorm:"column:is_completed"`

	ReleaseDate time.Time `gorm:"column:release_date"`

	// 统计字段通过 IncrementXxx / DecrementXxx 专用方法变更,
	// 走 SQL "col = col + 1" 原子表达式而非 "SELECT 后 UPDATE", 避免并发竞争。
	//
	// 注意: DB 里这两个字段是 INT (4 字节), 跟 anime 的 BIGINT 不同。
	// Go 端统一用 int64 (跟 proto + anime 一致, GORM 自动扩展 DB INT → Go int64, 不丢精度)。
	ViewCount     int64 `gorm:"column:view_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定表名, 不依赖 GORM 复数推测 (默认会推成 "dramas")。
func (Drama) TableName() string { return "drama" }

// OrderField 是 drama 列表的排序字段枚举, 配合 Repository.ListOrderBy 使用。
//
// 跟 anime.OrderField 比, **无 OrderByRating** (drama 表无 rating 字段)。
type OrderField string

const (
	OrderByFavoriteCount OrderField = "favorite_count" // 收藏数榜 (人气)
	OrderByViewCount     OrderField = "view_count"     // 观看数榜 (热度)
	OrderByReleaseDate   OrderField = "release_date"   // 最新发布榜
)
