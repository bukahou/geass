// Package music 实现音乐 (专辑 / 歌曲) 的三层架构, 读 music_* 四张新表。
//
// ⚠️ 与 internal/media/album 并存且【互不相干】: 那个读旧表 albums / tracks 只给 v1 (web),
// 本包读新表只给 v2。旧表以后要删, 那时 album 包一并退役。
//
// 数据模型以 MusicBrainz 为蓝本 (2026-09-15 由数据侧重建):
// 一首歌只存一份, 通过 music_album_song 挂到多张专辑; 署名用 JSON 表达多位歌手。
package music

import "time"

// MusicArtist 歌手。
type MusicArtist struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	Name       string    `gorm:"column:name"`
	SortName   string    `gorm:"column:sort_name"`
	ArtistType string    `gorm:"column:artist_type"`
	Country    string    `gorm:"column:country"`
	Aliases    string    `gorm:"column:aliases"`
	MBID       string    `gorm:"column:mbid"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

func (MusicArtist) TableName() string { return "music_artist" }

// MusicAlbum 专辑 (MB 的 release-group + 选定主 release)。
type MusicAlbum struct {
	ID    int64  `gorm:"column:id;primaryKey"`
	Title string `gorm:"column:title"`

	PrimaryArtistID int64 `gorm:"column:primary_artist_id"`
	// ArtistCredit 是 JSON 原文, 由 mapper 解析成结构化署名。
	ArtistCredit  string `gorm:"column:artist_credit"`
	ArtistDisplay string `gorm:"column:artist_display"`

	// AlbumType album/ep/single/compilation/soundtrack/other。
	// ⛔ 不可用 TrackCount 推断: single 的 TrackCount 全是 1, 但另有 19 张真专辑也只有 1 首。
	AlbumType string `gorm:"column:album_type"`
	Category  string `gorm:"column:category"`

	// ReleaseDate 原始发行日; ⚠️ 只知到年/月的行补了 01-01 / 01,
	// 展示前必须按 DatePrecision 截断 (那一步在网关)。
	ReleaseDate   *time.Time `gorm:"column:release_date"`
	DatePrecision string     `gorm:"column:date_precision"`

	// CoverPath 可为空 —— 24 张单曲没有封面, 契约里表现为 coverUrl 空串。
	CoverPath   string `gorm:"column:cover_path"`
	Description string `gorm:"column:description"`
	TrackCount  int32  `gorm:"column:track_count"`

	PlayCount     int64 `gorm:"column:play_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	MBReleaseGroupID string `gorm:"column:mb_release_group_id"`
	MBReleaseID      string `gorm:"column:mb_release_id"`
	ExternalIDs      string `gorm:"column:external_ids"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`

	// PrimaryArtistName 由 JOIN music_artist 填充, ⛔ 不是本表的列。
	PrimaryArtistName string `gorm:"column:primary_artist_name;->"`
}

func (MusicAlbum) TableName() string { return "music_album" }

// MusicSong 歌曲 (MB 的 recording)。
type MusicSong struct {
	ID    int64  `gorm:"column:id;primaryKey"`
	Title string `gorm:"column:title"`

	PrimaryArtistID int64  `gorm:"column:primary_artist_id"`
	ArtistCredit    string `gorm:"column:artist_credit"`
	ArtistDisplay   string `gorm:"column:artist_display"`

	Duration int32 `gorm:"column:duration"`
	// AudioPath mp3 相对路径; 表上有 UNIQUE, 导入按它幂等。
	AudioPath string `gorm:"column:audio_path"`
	// AudioStatus ok / truncated —— truncated 是文件本身不完整。
	AudioStatus string `gorm:"column:audio_status"`

	Lyrics string `gorm:"column:lyrics"`
	// LyricsFormat none / plain / lrc; lrc 带时间轴 (296/312)。
	LyricsFormat string `gorm:"column:lyrics_format"`

	PlayCount     int64 `gorm:"column:play_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	MBRecordingID string `gorm:"column:mb_recording_id"`
	ExternalIDs   string `gorm:"column:external_ids"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`

	// PrimaryArtistName 由 JOIN music_artist 填充, ⛔ 不是本表的列。
	PrimaryArtistName string `gorm:"column:primary_artist_name;->"`
}

func (MusicSong) TableName() string { return "music_song" }

// MusicAlbumSong 专辑曲目 (MB 的 track)。主键 (album_id, position)。
type MusicAlbumSong struct {
	AlbumID  int64 `gorm:"column:album_id"`
	Position int32 `gorm:"column:position"`
	SongID   int64 `gorm:"column:song_id"`
}

func (MusicAlbumSong) TableName() string { return "music_album_song" }
