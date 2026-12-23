package admin

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bukahou/geass/pkg/gormdb"
)

// 总览 / 观看两页的查询。时间条件一律用 site_day.go 的墙上时间, 类型相关的表名与列名一律来自注册表。

// DayTypeSeconds 一天里某一类的观看时长。
type DayTypeSeconds struct {
	Date      string
	MediaType string
	Seconds   int64
}

// HourSeconds 一个时段 (0–23) 的观看时长。
type HourSeconds struct {
	Hour    int32
	Seconds int64
}

// WatchedWorkRow 同一天、同一个人、同一部作品合成的一条观看。
type WatchedWorkRow struct {
	MediaType     string
	MediaID       int64
	UserName      string
	Seconds       int64
	LastStartedAt time.Time
	// Title 为 nil = 作品已不在片库
	Title     *string
	CoverPath string
}

// CompletionTypeRow 某一类的观看进度分布 (每条播放历史算一条)。
type CompletionTypeRow struct {
	MediaType string
	Completed int64
	AboveHalf int64
	BelowHalf int64
}

// LibraryTypeRow 片库里的一类。
type LibraryTypeRow struct {
	MediaType string
	Total     int64
	// Added 本月新增
	Added int64
	// Watched 有人看过的作品数; nil = 这一类不记播放历史
	Watched       *int64
	Favorites     int64
	LatestAddedAt *time.Time
	// Missing 各项资料缺口的作品数; 这一类不统计的项是 0
	Missing map[metadataField]int64 `gorm:"-"`
}

// watchLogWindow 按 started_at 取窗口的条件 (两个参数由 dayWindow.args 给)。
const watchLogWindow = "started_at >= ? AND started_at < ?"

func (w dayWindow) args() []any { return []any{siteWallTime(w.From), siteWallTime(w.To)} }

// WatchSecondsByDay 窗口内每天、每类的观看时长; 没人看的日子没有行。
func (r *Repository) WatchSecondsByDay(ctx context.Context, w dayWindow) ([]DayTypeSeconds, error) {
	var rows []DayTypeSeconds
	err := r.db.WithContext(ctx).Raw(
		"SELECT DATE_FORMAT(started_at,'%Y-%m-%d') AS date, media_type, SUM(seconds) AS seconds"+
			" FROM watch_log WHERE "+watchLogWindow+" GROUP BY 1, 2 ORDER BY 1, 2", w.args()...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询每天观看时长失败: %w", err)
	}
	return rows, nil
}

// WatchSecondsByHour 窗口内按钟点累计的观看时长; 没人看的钟点没有行。
func (r *Repository) WatchSecondsByHour(ctx context.Context, w dayWindow) ([]HourSeconds, error) {
	var rows []HourSeconds
	err := r.db.WithContext(ctx).Raw(
		"SELECT HOUR(started_at) AS hour, SUM(seconds) AS seconds FROM watch_log WHERE "+watchLogWindow+" GROUP BY 1 ORDER BY 1",
		w.args()...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询分时段观看时长失败: %w", err)
	}
	return rows, nil
}

// RecentWatchedWorks 最近观看: 同一天、同一个人、同一部作品合成一条, 按当天最后一段的时刻倒序。
func (r *Repository) RecentWatchedWorks(ctx context.Context, w dayWindow, limit int) ([]WatchedWorkRow, error) {
	var rows []WatchedWorkRow
	err := r.db.WithContext(ctx).Raw(`
SELECT g.media_type, g.media_id, g.seconds, g.last_started_at,
       COALESCE(NULLIF(u.display_name,''), u.username, '') AS user_name
FROM (
  SELECT DATE_FORMAT(started_at,'%Y-%m-%d') AS day, user_id, media_type, media_id,
         SUM(seconds) AS seconds, MAX(started_at) AS last_started_at
  FROM watch_log WHERE `+watchLogWindow+`
  GROUP BY 1, 2, 3, 4
  ORDER BY last_started_at DESC, media_type, media_id LIMIT ?
) g LEFT JOIN users u ON u.id = g.user_id
ORDER BY g.last_started_at DESC, g.media_type, g.media_id`, append(w.args(), limit)...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询最近观看失败: %w", err)
	}
	if err := r.fillWorks(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// fillWorks 按类型批量补标题与封面; 作品已不在片库的那条 Title 保持 nil。
func (r *Repository) fillWorks(ctx context.Context, rows []WatchedWorkRow) error {
	ids := map[string][]int64{}
	for _, row := range rows {
		ids[row.MediaType] = append(ids[row.MediaType], row.MediaID)
	}
	type work struct {
		ID        int64
		Title     string
		CoverPath string
	}
	for _, t := range mediaTables {
		if len(ids[t.Type]) == 0 {
			continue
		}
		var works []work
		q := fmt.Sprintf("SELECT m.id, COALESCE(m.`%s`,'') AS title, %s AS cover_path FROM `%s` m WHERE m.id IN ?", t.TitleCol, t.coverExpr(), t.Table)
		if err := r.db.WithContext(ctx).Raw(q, ids[t.Type]).Scan(&works).Error; err != nil {
			return fmt.Errorf("查询 %s 的标题与封面失败: %w", t.Type, err)
		}
		byID := make(map[int64]work, len(works))
		for _, wk := range works {
			byID[wk.ID] = wk
		}
		for i := range rows {
			if wk, ok := byID[rows[i].MediaID]; ok && rows[i].MediaType == t.Type {
				rows[i].Title, rows[i].CoverPath = &wk.Title, wk.CoverPath
			}
		}
	}
	return nil
}

// CompletionByType 每类的观看进度分布, 从多到少; 没有播放历史的类型没有行。
func (r *Repository) CompletionByType(ctx context.Context) ([]CompletionTypeRow, error) {
	var rows []CompletionTypeRow
	err := r.db.WithContext(ctx).Raw(`
SELECT media_type,
       SUM(COALESCE(is_completed,0) = 1) AS completed,
       SUM(COALESCE(is_completed,0) = 0 AND COALESCE(progress_percent,0) >= 50) AS above_half,
       SUM(COALESCE(is_completed,0) = 0 AND COALESCE(progress_percent,0) < 50) AS below_half
FROM history GROUP BY media_type ORDER BY COUNT(*) DESC, media_type`).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询看完程度失败: %w", err)
	}
	return rows, nil
}

// loginStatusFailed 是 user_logins.login_status 里「登录失败」的取值, 由 user 服务写入 (internal/user/model)。
// 服务之间不互相 import, 所以这里另写一份。
const loginStatusFailed = "失败"

// CountFailedLogins 窗口内登录失败的次数。用户名不存在的尝试不写 user_logins, 不在这里面。
func (r *Repository) CountFailedLogins(ctx context.Context, w dayWindow) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Raw(
		"SELECT COUNT(*) FROM user_logins WHERE login_status = ? AND login_time >= ? AND login_time < ?",
		append([]any{loginStatusFailed}, w.args()...)...).Scan(&n).Error
	if err != nil {
		return 0, fmt.Errorf("统计登录失败次数失败: %w", err)
	}
	return n, nil
}

// LibraryTypes 片库每类一行 (注册表顺序): 总数、本月新增、看过的作品数、收藏数、最近入库、各项资料缺口。
// 一条 UNION ALL 取全部类型: 每类要数的都在同一张表上, 分开查要多打八次库。
func (r *Repository) LibraryTypes(ctx context.Context, monthStart time.Time) ([]LibraryTypeRow, error) {
	var (
		parts []string
		args  []any
	)
	for _, t := range mediaTables {
		watched := "NULL"
		if t.InHistory {
			watched = fmt.Sprintf("COALESCE(SUM(EXISTS (SELECT 1 FROM history h WHERE h.media_type = '%s' AND h.media_id = m.id)),0)", t.Type)
		}
		cols := []string{
			fmt.Sprintf("'%s' AS media_type", t.Type),
			"COUNT(*) AS total",
			"COALESCE(SUM(m.created_at >= ?),0) AS added",
			watched + " AS watched",
			fmt.Sprintf("(SELECT COUNT(*) FROM favorites WHERE media_type = '%s') AS favorites", t.Type),
			"MAX(m.created_at) AS latest_added_at",
		}
		for _, f := range metadataFields {
			missing := "0"
			if cond, ok := missingCondition(t, f); ok {
				missing = "COALESCE(SUM(" + cond + "),0)"
			}
			cols = append(cols, fmt.Sprintf("%s AS missing_%s", missing, f))
		}
		parts = append(parts, fmt.Sprintf("SELECT %s FROM `%s` m", strings.Join(cols, ", "), t.Table))
		args = append(args, t.createdAtWallTime(monthStart))
	}

	var rows []struct {
		LibraryTypeRow     `gorm:"embedded"`
		MissingTags        int64
		MissingDescription int64
		MissingReleaseDate int64
		MissingCover       int64
	}
	if err := r.db.WithContext(ctx).Raw(strings.Join(parts, "\nUNION ALL\n"), args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("统计片库失败: %w", err)
	}
	byType := make(map[string]LibraryTypeRow, len(rows))
	for _, row := range rows {
		out := row.LibraryTypeRow
		out.Missing = map[metadataField]int64{
			fieldTags: row.MissingTags, fieldDescription: row.MissingDescription,
			fieldReleaseDate: row.MissingReleaseDate, fieldCover: row.MissingCover,
		}
		byType[row.MediaType] = out
	}
	out := make([]LibraryTypeRow, 0, len(mediaTables))
	for _, t := range mediaTables {
		row, ok := byType[t.Type]
		if !ok {
			return nil, fmt.Errorf("统计片库失败: 结果里没有 %s", t.Type)
		}
		if row.LatestAddedAt != nil && !t.CreatedAtIsTimestamp {
			at := gormdb.DatetimeUTC(*row.LatestAddedAt)
			row.LatestAddedAt = &at
		}
		out = append(out, row)
	}
	return out, nil
}
