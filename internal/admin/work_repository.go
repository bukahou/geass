package admin

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 作品列表与详情的查询。九类作品合成一张表再排序分页; 观看、收藏的数在外层按 (类型, 编号) 接上, 列表与详情共用。

// WorkRow 作品列表的一行。
type WorkRow struct {
	MediaType   string
	ID          int64
	Title       string
	Byline      string
	Code        string
	ReleaseYear *int32
	ItemCount   int64
	CoverPath   string
	// AddedAt 为 nil = 库里没有入库时刻
	AddedAt *time.Time
	// Viewers 看过的人数; 不记播放历史的类型恒为 0, 由 service 换成「没有」
	Viewers        int64
	LastWatchedAt  *time.Time
	Favorites      int64
	WatchedSeconds int64

	MissingTags        bool
	MissingDescription bool
	MissingReleaseDate bool
	MissingCover       bool
}

func (w WorkRow) missing() []metadataField {
	flags := map[metadataField]bool{
		fieldTags: w.MissingTags, fieldDescription: w.MissingDescription,
		fieldReleaseDate: w.MissingReleaseDate, fieldCover: w.MissingCover,
	}
	var out []metadataField
	for _, f := range metadataFields {
		if flags[f] {
			out = append(out, f)
		}
	}
	return out
}

// WorkSort 作品列表的排序。
type WorkSort string

const (
	sortAddedAt        WorkSort = "added_at"
	sortViewers        WorkSort = "viewers"
	sortFavorites      WorkSort = "favorites"
	sortWatchedSeconds WorkSort = "watched_seconds"
	sortLastWatchedAt  WorkSort = "last_watched_at"
)

// workSorts 是闭集: 值就是外层查询的列名, 直接拼进 SQL。
var workSorts = map[WorkSort]bool{sortAddedAt: true, sortViewers: true, sortFavorites: true, sortWatchedSeconds: true, sortLastWatchedAt: true}

// workColumns 一类作品取成统一的列。文字列都过 ciText, 否则各表排序规则不同合不到一起。
func workColumns(t mediaTable, order int) string {
	p := t.profile()
	optional := func(col string) string {
		if col == "" {
			return "''"
		}
		return ciText("COALESCE(m.`" + col + "`,'')")
	}
	year, count := "NULL", "0"
	if t.DateCol != "" {
		year = "YEAR(m.`" + t.DateCol + "`)"
	}
	if p.Count != "" {
		count = "COALESCE(m.`" + p.Count + "`,0)"
	}
	cols := []string{
		fmt.Sprintf("'%s' AS media_type", t.Type),
		fmt.Sprintf("%d AS type_order", order),
		"m.id",
		optional(t.TitleCol) + " AS title",
		optional(p.Byline) + " AS byline",
		optional(p.Code) + " AS code",
		year + " AS release_year",
		count + " AS item_count",
		optional(t.CoverCol) + " AS cover_path",
		t.createdAtSiteExpr() + " AS added_at",
	}
	for _, f := range metadataFields {
		missing := "FALSE"
		if cond, ok := missingCondition(t, f); ok {
			missing = cond
		}
		cols = append(cols, fmt.Sprintf("%s AS missing_%s", missing, f))
	}
	return strings.Join(cols, ", ")
}

// ListWorks 取符合条件的作品里的一段。同值时再按入库新旧、类型、编号排, 次序唯一, 翻页不重不漏。
func (r *Repository) ListWorks(ctx context.Context, tables []mediaTable, f WorkFilter, sort WorkSort, limit, offset int) ([]WorkRow, error) {
	if !workSorts[sort] {
		return nil, fmt.Errorf("未知的作品排序: %s", sort)
	}
	var (
		parts []string
		args  []any
	)
	for i, t := range tables {
		cond, ok := f.condition(t)
		if !ok {
			continue
		}
		parts = append(parts, fmt.Sprintf("SELECT %s FROM `%s` m WHERE %s", workColumns(t, i), t.Table, cond.sql))
		args = append(args, cond.args...)
	}
	if len(parts) == 0 {
		return nil, nil
	}
	// 三个聚合各扫一次表, 不在九个分支里各查一遍
	q := `SELECT w.*, COALESCE(v.viewers,0) AS viewers, v.last_watched_at, COALESCE(f.favorites,0) AS favorites, COALESCE(l.watched_seconds,0) AS watched_seconds
FROM (` + strings.Join(parts, "\nUNION ALL\n") + `) w
LEFT JOIN (SELECT media_type, media_id, COUNT(DISTINCT user_id) AS viewers, MAX(played_at) AS last_watched_at FROM history GROUP BY media_type, media_id) v
  ON v.media_type = w.media_type AND v.media_id = w.id
LEFT JOIN (SELECT media_type, media_id, COUNT(*) AS favorites FROM favorites GROUP BY media_type, media_id) f
  ON f.media_type = w.media_type AND f.media_id = w.id
LEFT JOIN (SELECT media_type, media_id, SUM(seconds) AS watched_seconds FROM watch_log GROUP BY media_type, media_id) l
  ON l.media_type = w.media_type AND l.media_id = w.id
ORDER BY ` + string(sort) + ` DESC, added_at DESC, type_order, id DESC LIMIT ? OFFSET ?`
	var rows []WorkRow
	if err := r.db.WithContext(ctx).Raw(q, append(args, limit, offset)...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询作品列表失败: %w", err)
	}
	return rows, nil
}

// WorkTypeCount 一类作品的总数与其中符合条件的数。
type WorkTypeCount struct {
	MediaType string
	Total     int64
	Matched   int64
}

// CountWorks 每类一行: 一共多少、符合条件的多少。only 不为空时, 其他类的 Matched 为 0。
func (r *Repository) CountWorks(ctx context.Context, tables []mediaTable, only string, f WorkFilter) ([]WorkTypeCount, error) {
	var (
		parts []string
		args  []any
	)
	for _, t := range tables {
		matched := "0"
		if cond, ok := f.condition(t); ok && (only == "" || only == t.Type) {
			matched = "COALESCE(SUM(" + cond.sql + "),0)"
			args = append(args, cond.args...)
		}
		parts = append(parts, fmt.Sprintf("SELECT '%s' AS media_type, COUNT(*) AS total, %s AS matched FROM `%s` m", t.Type, matched, t.Table))
	}
	var rows []WorkTypeCount
	if err := r.db.WithContext(ctx).Raw(strings.Join(parts, "\nUNION ALL\n"), args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("统计作品数失败: %w", err)
	}
	byType := make(map[string]WorkTypeCount, len(rows))
	for _, row := range rows {
		byType[row.MediaType] = row
	}
	out := make([]WorkTypeCount, 0, len(tables))
	for _, t := range tables {
		row, ok := byType[t.Type]
		if !ok {
			return nil, fmt.Errorf("统计作品数失败: 结果里没有 %s", t.Type)
		}
		out = append(out, row)
	}
	return out, nil
}

// WorkTextRow 详情里只有侧板才用的文字: 简介与资料 (与 workProfile.Facts 一一对应, 没填的是空串)。
type WorkTextRow struct {
	Description string
	Facts       []string
}

func (r *Repository) loadWorkText(ctx context.Context, t mediaTable, id int64) (WorkTextRow, error) {
	facts := t.profile().Facts
	cols := []string{"''"}
	if t.DescCol != "" {
		cols[0] = "m.`" + t.DescCol + "`"
	}
	for _, f := range facts {
		cols = append(cols, f.Expr)
	}
	values := make([]sql.NullString, len(cols))
	dest := make([]any, len(cols))
	for i := range values {
		dest[i] = &values[i]
	}
	q := fmt.Sprintf("SELECT %s FROM `%s` m WHERE m.id = ?", strings.Join(cols, ", "), t.Table)
	if err := r.db.WithContext(ctx).Raw(q, id).Row().Scan(dest...); err != nil {
		return WorkTextRow{}, fmt.Errorf("查询 %s 的资料失败: %w", t.Type, err)
	}
	out := WorkTextRow{Description: values[0].String}
	for _, v := range values[1:] {
		out.Facts = append(out.Facts, v.String)
	}
	return out, nil
}

// TagRow 标签库里的一个标签。
type TagRow struct {
	ID   int64
	Name string
}

func (r *Repository) listWorkTags(ctx context.Context, t mediaTable, id int64) ([]TagRow, error) {
	if t.TagTable == "" {
		return nil, nil
	}
	var rows []TagRow
	q := fmt.Sprintf("SELECT t.id, t.name FROM `%s` x JOIN tags t ON t.id = x.tag_id WHERE x.`%s` = ? ORDER BY t.id", t.TagTable, t.TagFK)
	if err := r.db.WithContext(ctx).Raw(q, id).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 的标签失败: %w", t.Type, err)
	}
	return rows, nil
}

// WorkWatchRow 谁看过: 同一天、同一个人合成一条。
type WorkWatchRow struct {
	UserID        *binuuid.ID // nil = 账号已经不在了
	UserName      string
	Seconds       int64
	Sessions      int32
	LastStartedAt time.Time
}

func (r *Repository) listWorkWatches(ctx context.Context, mediaType string, id int64, limit int) ([]WorkWatchRow, error) {
	var rows []WorkWatchRow
	err := r.db.WithContext(ctx).Raw(`
SELECT u.id AS user_id, COALESCE(NULLIF(u.display_name,''), u.username, '') AS user_name, g.seconds, g.sessions, g.last_started_at
FROM (
  SELECT DATE_FORMAT(started_at,'%Y-%m-%d') AS day, user_id, SUM(seconds) AS seconds, COUNT(*) AS sessions, MAX(started_at) AS last_started_at
  FROM watch_log WHERE media_type = ? AND media_id = ?
  GROUP BY 1, 2
  ORDER BY last_started_at DESC, user_id LIMIT ?
) g LEFT JOIN admin_accounts u ON u.id = g.user_id
ORDER BY g.last_started_at DESC, g.user_id`, mediaType, id, limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询谁看过失败: %w", err)
	}
	return rows, nil
}

// lastProgress 最近一次观看看到百分之几; 没人看过、或那一次没有记进度 → nil。
func (r *Repository) lastProgress(ctx context.Context, mediaType string, id int64) (*int32, error) {
	var rows []struct{ Percent *int32 }
	err := r.db.WithContext(ctx).Raw(`
SELECT CASE WHEN is_completed = 1 THEN 100 ELSE CAST(ROUND(progress_percent) AS SIGNED) END AS percent
FROM history WHERE media_type = ? AND media_id = ? ORDER BY played_at DESC, id DESC LIMIT 1`, mediaType, id).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询最近进度失败: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0].Percent, nil
}

// WorkDetailRows 详情侧板的全部数据。
type WorkDetailRows struct {
	Work         WorkRow
	Text         WorkTextRow
	Tags         []TagRow
	Watches      []WorkWatchRow
	LastProgress *int32
}

// LoadWork 取一部作品; found = false 表示不在片库。
func (r *Repository) LoadWork(ctx context.Context, t mediaTable, id int64, watchLimit int) (out WorkDetailRows, found bool, err error) {
	rows, err := r.ListWorks(ctx, []mediaTable{t}, WorkFilter{Only: map[string][]int64{t.Type: {id}}}, sortAddedAt, 1, 0)
	if err != nil || len(rows) == 0 {
		return WorkDetailRows{}, false, err
	}
	out.Work = rows[0]
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		out.Text, err = r.loadWorkText(gctx, t, id)
		return err
	})
	g.Go(func() (err error) {
		out.Tags, err = r.listWorkTags(gctx, t, id)
		return err
	})
	g.Go(func() (err error) {
		out.Watches, err = r.listWorkWatches(gctx, t.Type, id, watchLimit)
		return err
	})
	g.Go(func() (err error) {
		out.LastProgress, err = r.lastProgress(gctx, t.Type, id)
		return err
	})
	if err := g.Wait(); err != nil {
		return WorkDetailRows{}, false, err
	}
	return out, true, nil
}
