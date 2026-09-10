// Package movie 实现电影资源的三层架构。
//
// 资源特性 (threed/clip 骨架 + 电影特有的完整元数据):
//   - 【恒单集】: 不设 total_episodes。播放 URL 走扁平结构 BuildSingleEpisodeURL
//     (<folder>/index.m3u8), 不像 threed/clip 嵌 <NN>/ 子目录。
//     上下部影片 (如《赛德克·巴莱》) 录成两条记录, 标题带「上/下」——
//     比"一部电影两集"更贴合数据事实, 也省掉一个恒为 1 的噪音字段。
//   - 【元数据完整】: 电影是标准化程度最高的媒介, 由 TMDb 一次性补全
//     导演/编剧/主演/片长/评分/原名/标语/剧照。手工只填片名与 tmdb_id。
//   - 【多维筛选】: 标签 / 地区 / 年份 / 导演 / 主演。
//   - director / writers / actors 逗号分隔多值: 检索走 FIND_IN_SET 精确 token 匹配
//     (不会 "张艺" 误命中 "张艺谋"), used-* 由后端 split 去重。
package movie

import "time"

// Movie 对应表 geass_v2.movie。
//
// 可空列在 Go 侧一律用零值表达 (rating=0 → 无评分, runtime=0 → 未知),
// 不用指针: 电影的这些字段"缺失"与"为零"在业务上同义, 指针只会让每个消费点多一次判空。
type Movie struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// ---- 身份 ----

	// TitleCn 唯一必填业务字段, 同时是导入去重键 (uk_title_cn)。
	TitleCn       string    `gorm:"column:title_cn"`
	TitleOriginal string    `gorm:"column:title_original"`
	ReleaseDate   time.Time `gorm:"column:release_date"`
	Runtime       int32     `gorm:"column:runtime"` // 片长(分钟), 0=未知

	// ---- 出品 ----

	// Country 制片国家/地区, 合拍片逗号分隔 (US,GB)。
	Country  string `gorm:"column:country"`
	Language string `gorm:"column:language"`

	// ---- 主创 (逗号分隔多值) ----

	Director string `gorm:"column:director"`
	Writers  string `gorm:"column:writers"`
	Actors   string `gorm:"column:actors"`

	// ---- 呈现 ----

	Tagline     string `gorm:"column:tagline"`
	Description string `gorm:"column:description"`
	CoverURL    string `gorm:"column:cover_url"`
	// BackdropURL 横版剧照 —— 电影独有, 详情页顶部大图靠它。
	BackdropURL string `gorm:"column:backdrop_url"`

	// ---- 评价与溯源 ----

	// Rating 0.0-10.0, 0=无评分 (TMDb 无投票时即为 0, 与"未知"同义)。
	Rating float64 `gorm:"column:rating"`
	// TmdbID 留存以便随时重新拉取更新 (评分会随时间变)。
	TmdbID int32  `gorm:"column:tmdb_id"`
	ImdbID string `gorm:"column:imdb_id"`

	// ---- 媒体 (内部实现细节, 不出 API; proto reserved 18,19) ----

	MediaFolder string `gorm:"column:media_folder"`
	MediaFormat string `gorm:"column:media_format"`
	Resolution  string `gorm:"column:resolution"`

	// ---- 统计 ----

	ViewCount     int64 `gorm:"column:view_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定 DB 表名。
func (Movie) TableName() string { return "movie" }

type OrderField string

const (
	OrderByFavoriteCount OrderField = "favorite_count"
	OrderByViewCount     OrderField = "view_count"
	OrderByReleaseDate   OrderField = "release_date"
	// OrderByCreatedAt 最新入库 —— ⛔ 不是 release_date (那是"最新发布")。
	// ⚠️ 实际排序带第二键 id DESC, 见 repository 的 stableOrder。
	OrderByCreatedAt OrderField = "created_at"
	// OrderByRating 电影特有: 评分排序。NULL 评分排在最后 (见 repository 的排序处理)。
	OrderByRating OrderField = "rating"
)
