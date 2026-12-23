package admin

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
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
	UserID        *binuuid.ID // nil = 账号已经不在了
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

// RecentWatchedWorks 最近观看: 同一天、同一个人、同一部作品合成一条, 按当天最后一段的时刻倒序。user 为零值 = 所有人。
func (r *Repository) RecentWatchedWorks(ctx context.Context, w dayWindow, user binuuid.ID, limit int) ([]WatchedWorkRow, error) {
	var rows []WatchedWorkRow
	who, args := "", w.args()
	if !user.IsZero() {
		who, args = " AND user_id = ?", append(args, user)
	}
	err := r.db.WithContext(ctx).Raw(`
SELECT g.media_type, g.media_id, g.seconds, g.last_started_at, u.id AS user_id,
       COALESCE(NULLIF(u.display_name,''), u.username, '') AS user_name
FROM (
  SELECT DATE_FORMAT(started_at,'%Y-%m-%d') AS day, user_id, media_type, media_id,
         SUM(seconds) AS seconds, MAX(started_at) AS last_started_at
  FROM watch_log WHERE `+watchLogWindow+who+`
  GROUP BY 1, 2, 3, 4
  ORDER BY last_started_at DESC, media_type, media_id LIMIT ?
) g LEFT JOIN admin_accounts u ON u.id = g.user_id
ORDER BY g.last_started_at DESC, g.media_type, g.media_id`, append(args, limit)...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询最近观看失败: %w", err)
	}
	if err := r.fillWorks(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// fillWorks 补标题与封面; 作品已不在片库的那条 Title 保持 nil。
func (r *Repository) fillWorks(ctx context.Context, rows []WatchedWorkRow) error {
	refs := make([]workRef, 0, len(rows))
	for _, row := range rows {
		refs = append(refs, workRef{MediaType: row.MediaType, ID: row.MediaID})
	}
	names, err := r.listWorkNames(ctx, refs)
	if err != nil {
		return err
	}
	for i := range rows {
		if name, ok := names[refs[i]]; ok {
			rows[i].Title, rows[i].CoverPath = &name.Title, name.CoverPath
		}
	}
	return nil
}

// workName 一部作品的标题与封面。
type workName struct {
	ID        int64
	Title     string
	CoverPath string
}

// listWorkNames 按类型批量取标题与封面; 不在片库的没有。
func (r *Repository) listWorkNames(ctx context.Context, refs []workRef) (map[workRef]workName, error) {
	ids := idsByType(refs)
	out := make(map[workRef]workName, len(refs))
	for _, t := range mediaTables {
		if len(ids[t.Type]) == 0 {
			continue
		}
		var names []workName
		q := fmt.Sprintf("SELECT m.id, COALESCE(m.`%s`,'') AS title, %s AS cover_path FROM `%s` m WHERE m.id IN ?", t.TitleCol, t.coverExpr(), t.Table)
		if err := r.db.WithContext(ctx).Raw(q, ids[t.Type]).Scan(&names).Error; err != nil {
			return nil, fmt.Errorf("查询 %s 的标题与封面失败: %w", t.Type, err)
		}
		for _, name := range names {
			out[workRef{MediaType: t.Type, ID: name.ID}] = name
		}
	}
	return out, nil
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

// WatchTotal 一部作品一共看了多久、多少人看过。
type WatchTotal struct{ Seconds, Viewers int64 }

// WatchTotals 有人看过的每部作品的合计 (不限天数, 口径同作品列表)。
func (r *Repository) WatchTotals(ctx context.Context) (map[workRef]WatchTotal, error) {
	var rows []struct {
		MediaType string
		MediaID   int64
		WatchTotal
	}
	// 看过的人数按播放历史算, 它比逐次的观看记录开始得早; 两张表合着列, 不互相接
	err := r.db.WithContext(ctx).Raw(`
SELECT media_type, media_id, SUM(seconds) AS seconds, SUM(viewers) AS viewers FROM (
  SELECT ` + ciText("media_type") + ` AS media_type, media_id, SUM(seconds) AS seconds, 0 AS viewers FROM watch_log GROUP BY 1, 2
  UNION ALL
  SELECT ` + ciText("media_type") + `, media_id, 0, COUNT(DISTINCT user_id) FROM history GROUP BY 1, 2
) t GROUP BY media_type, media_id`).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询每部作品的观看合计失败: %w", err)
	}
	out := make(map[workRef]WatchTotal, len(rows))
	for _, row := range rows {
		out[workRef{MediaType: row.MediaType, ID: row.MediaID}] = row.WatchTotal
	}
	return out, nil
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

// LatestAddedAt 每一类最近一部的入库时刻; 一部都没有的类型不在结果里。
func (r *Repository) LatestAddedAt(ctx context.Context) (map[string]*time.Time, error) {
	parts := make([]string, len(mediaTables))
	for i, t := range mediaTables {
		parts[i] = fmt.Sprintf("SELECT '%s' AS media_type, MAX(m.created_at) AS added_at FROM `%s` m", t.Type, t.Table)
	}
	var rows []struct {
		MediaType string
		AddedAt   *time.Time
	}
	if err := r.db.WithContext(ctx).Raw(strings.Join(parts, " UNION ALL ")).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询最近入库的时刻失败: %w", err)
	}
	out := map[string]*time.Time{}
	for _, row := range rows {
		t, err := lookupMediaTable(row.MediaType)
		if err != nil {
			return nil, err
		}
		if row.AddedAt == nil {
			continue
		}
		at := *row.AddedAt
		if !t.CreatedAtIsTimestamp {
			at = gormdb.DatetimeUTC(at)
		}
		out[row.MediaType] = &at
	}
	return out, nil
}
