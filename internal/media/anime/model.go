// Package anime 实现动漫资源的三层架构 (model / repository / service)。
//
// 主表 anime + 子表 anime_episodes, 通过关联表 anime_tags 与 tag 资源连接。
// 资源特性: 多集动画 (TV/OVA/ONA 等), 每集 HLS 转码后独立子文件夹。
package anime

import "time"

// Anime 对应表 geass_v2.anime, 是一部动漫作品的元数据聚合。
//
// 该 struct 同时承担 DB model 和 service 返回视图两种角色 (CoverURL 在
// service.enrichCoverURL 后会被替换为含 CDN 域名的完整 URL)。
type Anime struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// 多语言标题。业务约定以 title_jp 为主标识 (一部作品的"官方正名"),
	// title_cn / title_en 作为本地化辅助, 可空。
	TitleCN string `gorm:"column:title_cn"`
	TitleJP string `gorm:"column:title_jp"`
	TitleEN string `gorm:"column:title_en"`

	Description string `gorm:"column:description"`

	// CoverURL 在 DB 中存的是相对路径 (如 "anime/Mugen_Gacha/cover.jpg")。
	// service 层会拼接 CDN base URL 得到完整可访问地址。
	CoverURL string `gorm:"column:cover_url"`

	// MediaFolder 是 HLS 切片文件夹前缀 (如 "/anime_hls/Mugen_Gacha/"),
	// 配合 EpisodeNum + MediaFormat 推导出每集 URL。
	MediaFolder string `gorm:"column:media_folder"`

	// MediaFormat 取值: "hls" / "mp4" / "mkv"。
	// 默认走 HLS 切片播放, mp4 / mkv 作为未转码原始格式的回退播放方式。
	MediaFormat string `gorm:"column:media_format"`

	// AnimeType 取值: "TV" / "Movie" / "OVA" / "ONA" / "Special"。
	AnimeType string `gorm:"column:anime_type"`

	TotalEpisodes int32 `gorm:"column:total_episodes"`
	IsCompleted   bool  `gorm:"column:is_completed"`

	Studio   string `gorm:"column:studio"`
	Director string `gorm:"column:director"`

	ReleaseDate time.Time `gorm:"column:release_date"`

	// Season 格式为 "{年}{季度}", 如 "2024冬" / "2025春" / "2025夏" / "2025秋"。
	// ListByYear 用 LIKE "{year}%" 前缀匹配以命中该年所有季度。
	Season string `gorm:"column:season"`

	// 统计字段通过 IncrementXxx / DecrementXxx 专用方法变更,
	// 走 SQL "col = col + 1" 原子表达式而非 "SELECT 后 UPDATE", 避免并发竞争。
	ViewCount     int64   `gorm:"column:view_count"`
	FavoriteCount int64   `gorm:"column:favorite_count"`
	Rating        float64 `gorm:"column:rating"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定表名, 不依赖 GORM 复数推测 (anime 复数不规则)。
func (Anime) TableName() string { return "anime" }

// Episode 对应子表 geass_v2.anime_episodes, 表示动漫的单集。
// 通过 AnimeID 外键关联主表 Anime。
type Episode struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	AnimeID    int64     `gorm:"column:anime_id"`
	EpisodeNum int32     `gorm:"column:episode_num"`
	Title      string    `gorm:"column:title"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName 显式指定表名 (跟 Anime 同理)。
func (Episode) TableName() string { return "anime_episodes" }

// OrderField 是 anime 列表的排序字段枚举, 配合 Repository.ListOrderBy 使用。
// 取代 Java 旧版"每种排序一个独立方法"的写法, 降低接口面积。
type OrderField string

const (
	OrderByFavoriteCount OrderField = "favorite_count" // 收藏数榜 (人气)
	OrderByViewCount     OrderField = "view_count"     // 观看数榜 (热度)
	OrderByReleaseDate   OrderField = "release_date"   // 最新发布榜
	OrderByRating        OrderField = "rating"         // 评分榜
	// OrderByCreatedAt 最新入库 —— ⛔ 不是 release_date (那是"最新发布")。
	// ⚠️ 实际排序带第二键 id DESC, 见 repository 的 stableOrder。
	OrderByCreatedAt OrderField = "created_at"
)
