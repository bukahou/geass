package model

import "time"

// Stats 对应 DB 表 geass_v2.user_stats。
//
// 设计:
//   - user_id UNIQUE, 一对一
//   - GetStats 接口只读 (Java 旧版没有写入逻辑)
//   - 实际更新由 history / favorite 服务在播放/收藏时反向更新 (跨服务异步, 暂未实现)
//   - 当前 GetStats 找不到时返回默认零值 (lazy create)
type Stats struct {
	ID                int64     `gorm:"column:id;primaryKey"`
	UserID            int64     `gorm:"column:user_id"`
	TotalWatchTime    int32     `gorm:"column:total_watch_time"` // 秒
	TotalPlays        int32     `gorm:"column:total_plays"`
	AnimeCount        int32     `gorm:"column:anime_count"`
	AVCount           int32     `gorm:"column:av_count"`
	UraAnimeCount     int32     `gorm:"column:ura_anime_count"`
	ThreedCount       int32     `gorm:"column:threed_count"`
	MusicCount        int32     `gorm:"column:music_count"`
	FavoriteCount     int32     `gorm:"column:favorite_count"`
	LastWatchDate     *time.Time `gorm:"column:last_watch_date"`    // DATE, nullable
	MostWatchedGenre  string    `gorm:"column:most_watched_genre"`
	StreakDays        int32     `gorm:"column:streak_days"`
	LongestStreak     int32     `gorm:"column:longest_streak"`
	CreatedAt         time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt         time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

func (Stats) TableName() string { return "user_stats" }

// DefaultStats 返回新用户零值统计 (GetStats 查不到时返回)。
func DefaultStats(userID int64) *Stats {
	return &Stats{
		UserID: userID,
	}
}
