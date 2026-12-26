package history

import (
	"context"
	"errors"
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
	// StartedAt 该天第一次打开这部作品的时刻 (RFC3339)。
	// ⚠️ 与 dayExpr 同理, 在 SQL 里就格式化成字符串 —— DATETIME 列经
	// parseTime=True 扫进 string 会带上驱动的格式, 而契约要的是固定形状。
	StartedAt string `gorm:"column:started"`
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
	// types 非空时只算这些类型 (内容领域, 见 withTypes)
	DaysInRange(ctx context.Context, userID binuuid.ID, from, to string, tz string, types []string) ([]DayStat, error)
	// EntriesInRange 按天 × 作品聚合。
	EntriesInRange(ctx context.Context, userID binuuid.ID, from, to string, tz string, types []string) ([]DayEntry, error)
	// DistinctDaysUpTo 取 <= end 的有记录日期 (倒序, 最多 limit 天)。
	// ⭐ 给"真实连续天数"用 —— 它必须能【跨月】往回数。
	DistinctDaysUpTo(ctx context.Context, userID binuuid.ID, end string, tz string, limit int, types []string) ([]string, error)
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
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return s.db.WithContext(ctx).Create(w).Error
}

// storageTZ 是 DATETIME 列里存的【墙上时间】所属的时区。
//
// ⚠️⚠️⚠️ 它是 +09:00 而【不是】UTC —— 这一点反直觉, 2026-09-08 实测踩过:
//
// 连接串里有 loc=Asia%2FTokyo (见 config 仓的 GEASS_*_DB_DSN), 于是 go-sql-driver
// 把 time.Time 【按东京时间格式化】后写进 DATETIME 列。也就是说库里存的
// 23:45 就是东京的 23:45, 不是 UTC 的 23:45。
//
// ⛔ 一开始我写的是 '+00:00' (以为存的是 UTC), 结果 CONVERT_TZ 又加了 9 小时:
// 23:45 JST 观看被算成【第二天】。实测查出来是 2026-09-09, 正确答案是 2026-09-08。
// ⚠️ 这个错的影响面是"傍晚之后看的全部记到第二天" —— 也就是绝大多数观看,
// 而热力日历、连续天数、月度小结会跟着一起错, 且没有任何报错。
//
// ⚠️ 若哪天把 DSN 的 loc 改成 UTC, 这里必须一起改, 否则同一个 bug 会反向重现。
const storageTZ = "+09:00"

// dayExpr 把 started_at 从存储时区换算到用户时区再取日期。
//
// ⭐ 用户时区就是 storageTZ 时它是恒等变换 (当前唯一的情况);
// 保留这一层是为了将来支持别的时区时不用改查询形状。
// ⚠️⚠️ 用 DATE_FORMAT 而【不是】DATE(): DATE() 返回的是 DATE 类型, 而连接串
// 带 parseTime=True, 驱动会把它解析成 time.Time, 再扫进 string 字段就变成
// "2026-09-08T00:00:00+09:00" —— 而契约要的是 "2026-09-08"。
// ⛔ 网关那边按 "2006-01-02" 解析这个串会失败, 于是每一天都退化成 0001-01-01,
// 热力日历整个画不出来。2026-09-08 实测踩过。
// ⇒ 在 SQL 里就格式化成字符串, 让它从头到尾都是字符串。
const dayExpr = "DATE_FORMAT(CONVERT_TZ(started_at, '" + storageTZ + "', ?), '%Y-%m-%d')"

// withTypes 内容领域过滤 (2026-10-11 用户裁定: 日记只算公开作品): types 为空 = 不过滤。
func withTypes(q *gorm.DB, types []string) *gorm.DB {
	if len(types) == 0 {
		return q
	}
	return q.Where("media_type IN ?", types)
}

func (s *watchLogStore) DaysInRange(ctx context.Context, userID binuuid.ID, from, to, tz string, types []string) ([]DayStat, error) {
	var out []DayStat
	err := withTypes(s.db.WithContext(ctx).Model(&WatchLog{}), types).
		Select(dayExpr+" AS d, COUNT(DISTINCT media_type, media_id, episode) AS episodes, SUM(seconds) AS seconds", tz).
		Where("user_id = ?", userID).
		Where(dayExpr+" BETWEEN ? AND ?", tz, from, to).
		Group("d").Order("d DESC").Scan(&out).Error
	return out, err
}

func (s *watchLogStore) EntriesInRange(ctx context.Context, userID binuuid.ID, from, to, tz string, types []string) ([]DayEntry, error) {
	var out []DayEntry
	err := withTypes(s.db.WithContext(ctx).Model(&WatchLog{}), types).
		Select(dayExpr+" AS d, media_type, media_id, MIN(episode) AS ep_from, MAX(episode) AS ep_to, "+
			"SUM(seconds) AS seconds, DATE_FORMAT(MIN(CONVERT_TZ(started_at, '"+storageTZ+"', ?)), '%Y-%m-%dT%H:%i:%S') AS started", tz, tz).
		Where("user_id = ?", userID).
		Where(dayExpr+" BETWEEN ? AND ?", tz, from, to).
		Group("d, media_type, media_id").
		// ⭐ 契约承诺的顺序: 当天最近看的在前 (同一秒开始的几部再按类型、作品 id, 先后才固定)。⛔ 客户端不必自己排。
		Order("d DESC, started DESC, media_type, media_id").Scan(&out).Error
	return out, err
}

func (s *watchLogStore) DistinctDaysUpTo(ctx context.Context, userID binuuid.ID, end, tz string, limit int, types []string) ([]string, error) {
	var out []string
	err := withTypes(s.db.WithContext(ctx).Model(&WatchLog{}), types).
		Select("DISTINCT "+dayExpr+" AS d", tz).
		Where("user_id = ?", userID).
		Where(dayExpr+" <= ?", tz, end).
		Order("d DESC").Limit(limit).Pluck("d", &out).Error
	return out, err
}

// logWatchLogFailure 观看日志写失败只记日志。
//
// ⛔ 不返回给调用方 —— 它是附带产物, 失败不该让"保存播放进度"这个主操作失败:
// 用户会以为进度没存上而重看一遍。
func (s *service) logWatchLogFailure(ctx context.Context, err error) {
	slog.WarnContext(ctx, "写观看日志失败 (日记会少这一段, 播放进度不受影响)", "err", err)
}
