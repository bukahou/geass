// Package album 实现音乐专辑 + 曲目资源的三层架构。
//
// 跟视频资源完全不同的领域:
//   - mp3 直接文件 (非 HLS), URL = <cdn>/<file_path> 直接拼
//   - tracks 是核心子表 (不是辅助), 业务焦点是单曲
//   - 无 album_tags 关联表
//   - 统计字段叫 play_count (不是 view_count)
//
// Go 包名 album (单数), DB 表名 albums (复数) + tracks (复数), TableName() 显式指定。
package album

import "time"

// Album 对应表 geass_v2.albums, 音乐专辑元数据。
type Album struct {
	ID            int64     `gorm:"column:id;primaryKey"`
	Title         string    `gorm:"column:title"`
	Artist        string    `gorm:"column:artist"`
	Category      string    `gorm:"column:category"`
	CoverURL      string    `gorm:"column:cover_url"`
	FolderPath    string    `gorm:"column:folder_path"`
	ReleaseDate   time.Time `gorm:"column:release_date"`
	TotalTracks   int32     `gorm:"column:total_tracks"`
	Description   string    `gorm:"column:description"`
	PlayCount     int64     `gorm:"column:play_count"`
	FavoriteCount int64     `gorm:"column:favorite_count"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime"`

	// ExternalID / MetadataSource 是外部元数据来源的溯源信息 (74 张专辑中 51 张有值),
	// 由音乐元数据补全流程写入。跟 av.dmm_cid / drama.tmdb_id 同性质:
	// **外部稳定键, 仅入库去重与回填用, 不出 proto / OpenAPI** —— 前端无使用场景。
	ExternalID     int64  `gorm:"column:external_id"`     // itunes collectionId / deezer albumId
	MetadataSource string `gorm:"column:metadata_source"` // "itunes" / "deezer"
}

// TableName 显式指定 (DB 表名 albums 复数, Go 包名 album 单数)。
func (Album) TableName() string { return "albums" }

// Track 对应表 geass_v2.tracks, 单首曲目元数据。
//
// 注意: 无 UpdatedAt 字段 (DB 表 tracks 只有 created_at)。
type Track struct {
	ID            int64     `gorm:"column:id;primaryKey"`
	AlbumID       int64     `gorm:"column:album_id"`
	Title         string    `gorm:"column:title"`
	FilePath      string    `gorm:"column:file_path"`
	Duration      int32     `gorm:"column:duration"`
	TrackNum      int32     `gorm:"column:track_num"`
	Lyrics        string    `gorm:"column:lyrics"`
	PlayCount     int64     `gorm:"column:play_count"`
	FavoriteCount int64     `gorm:"column:favorite_count"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName 显式指定。
func (Track) TableName() string { return "tracks" }

// OrderField 列表排序字段枚举 (album 用 play_count 不是 view_count)。
type OrderField string

const (
	OrderByPlayCount     OrderField = "play_count"     // 播放榜
	OrderByFavoriteCount OrderField = "favorite_count" // 收藏榜
	OrderByReleaseDate   OrderField = "release_date"   // 最新发行
	// OrderByCreatedAt 最新入库 —— ⛔ 不是 release_date (那是"最新发布")。
	// ⚠️ 实际排序带第二键 id DESC, 见 repository 的 stableOrder。
	OrderByCreatedAt OrderField = "created_at"
)
