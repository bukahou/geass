package history

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// WatchLog 对应 DB 表 watch_log —— append-only 的观看时长日志。
type WatchLog struct {
	ID        int64      `gorm:"column:id;primaryKey"`
	UserID    binuuid.ID `gorm:"column:user_id"`
	MediaType string     `gorm:"column:media_type"`
	MediaID   int64      `gorm:"column:media_id"`
	Episode   int32      `gorm:"column:episode"`
	StartedAt time.Time  `gorm:"column:started_at"`
	Seconds   int32      `gorm:"column:seconds"`
}

// TableName 显式指定表名。
func (WatchLog) TableName() string { return "watch_log" }

// DayStat 某一天的聚合 —— 热力日历与按天分组用。
type DayStat struct {
	Date     string `gorm:"column:d"`
	Episodes int    `gorm:"column:episodes"`
	Seconds  int    `gorm:"column:seconds"`
}

// DayEntry 某一天里的一部作品。
type DayEntry struct {
	Date        string `gorm:"column:d"`
	MediaType   string `gorm:"column:media_type"`
	MediaID     int64  `gorm:"column:media_id"`
	EpisodeFrom int32  `gorm:"column:ep_from"`
	EpisodeTo   int32  `gorm:"column:ep_to"`
	Seconds     int    `gorm:"column:seconds"`
}

// WatchLogStore 是 watch_log 的数据访问。
//
// ⚠️ 与 Repository 分开: 它是【附带产物】的存储, 与"播放进度"这个主职责
// 是两件事。⛔ 混进 Repository 会让那个接口继续膨胀。
type WatchLogStore interface {
	// AppendOrMerge 追加一段; 同一 (user,type,id,episode) 且距上一段起点
	// 在 window 内则并入上一段。
	AppendOrMerge(ctx context.Context, w *WatchLog, window time.Duration) error
	// DaysInRange 按天聚合 [from, to] (含两端, 日期串 YYYY-MM-DD)。
	DaysInRange(ctx context.Context, userID binuuid.ID, from, to string, tz string) ([]DayStat, error)
	// EntriesInRange 按天 × 作品聚合。
	EntriesInRange(ctx context.Context, userID binuuid.ID, from, to string, tz string) ([]DayEntry, error)
}

type watchLogStore struct{ db *gorm.DB }

// NewWatchLogStore 构造观看日志存储。
func NewWatchLogStore(db *gorm.DB) WatchLogStore { return &watchLogStore{db: db} }

func (s *watchLogStore) AppendOrMerge(ctx context.Context, w *WatchLog, window time.Duration) error {
	// ⚠️ 先找同一集最近的一段。⛔ 不用 INSERT ... ON DUPLICATE:
	// 合并条件是"时间接近"而不是"键相同", 唯一索引表达不了它。
	var last WatchLog
	err := s.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ? AND episode = ?",
			w.UserID, w.MediaType, w.MediaID, w.Episode).
		Order("started_at DESC").First(&last).Error
	if err == nil && w.StartedAt.Sub(last.StartedAt) < window {
		return s.db.WithContext(ctx).Model(&WatchLog{}).
			Where("id = ?", last.ID).
			UpdateColumn("seconds", gorm.Expr("seconds + ?", w.Seconds)).Error
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return err
	}
	return s.db.WithContext(ctx).Create(w).Error
}

// dayExpr 把 started_at 换算到用户时区再取日期。
//
// ⚠️⚠️ 必须按【用户时区】切日, 不能用 DATE(started_at):
// DB 里存的是 UTC, 而"9 月 8 日看了几集"是按 JST 问的 ——
// 不换算的话日本时间上午 9 点之前看的全部落到前一天。
const dayExpr = "DATE(CONVERT_TZ(started_at, '+00:00', ?))"

func (s *watchLogStore) DaysInRange(ctx context.Context, userID binuuid.ID, from, to, tz string) ([]DayStat, error) {
	var out []DayStat
	err := s.db.WithContext(ctx).Model(&WatchLog{}).
		Select(dayExpr+" AS d, COUNT(DISTINCT media_type, media_id, episode) AS episodes, SUM(seconds) AS seconds", tz).
		Where("user_id = ?", userID).
		Where(dayExpr+" BETWEEN ? AND ?", tz, from, to).
		Group("d").Order("d DESC").Scan(&out).Error
	return out, err
}

func (s *watchLogStore) EntriesInRange(ctx context.Context, userID binuuid.ID, from, to, tz string) ([]DayEntry, error) {
	var out []DayEntry
	err := s.db.WithContext(ctx).Model(&WatchLog{}).
		Select(dayExpr+" AS d, media_type, media_id, MIN(episode) AS ep_from, MAX(episode) AS ep_to, SUM(seconds) AS seconds", tz).
		Where("user_id = ?", userID).
		Where(dayExpr+" BETWEEN ? AND ?", tz, from, to).
		Group("d, media_type, media_id").
		Order("d DESC, seconds DESC").Scan(&out).Error
	return out, err
}

// logWatchLogFailure 观看日志写失败只记日志。
//
// ⛔ 不返回给调用方 —— 它是附带产物, 失败不该让"保存播放进度"这个主操作失败:
// 用户会以为进度没存上而重看一遍。
func (s *service) logWatchLogFailure(ctx context.Context, err error) {
	slog.WarnContext(ctx, "写观看日志失败 (日记会少这一段, 播放进度不受影响)", "err", err)
}
