package admin

import (
	"context"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/gormdb"
)

// Repository 是 admin 的数据访问层: 直连 TiDB 的跨域聚合查询。
//
// 用 Raw SQL 而非 GORM struct 映射: 分析就是 JOIN + GROUP BY, 硬套 ORM
// 只会让查询意图变模糊。表名/列名全部来自 registry.go 的白名单, 不含用户输入。
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

// ============ 总览 ============

type TypeStatRow struct {
	MediaType   string
	TotalItems  int64
	ViewSum     int64
	FavoriteSum int64
}

// 观看与收藏一律从行为表现算 (history / favorites), ⛔ 不读媒体表上的 view_count / favorite_count:
// 那两列没有任何写入路径, 是早年留下的残值。
// 「观看」= 看过的人数: history 一集一行, 行数随集数膨胀, 不能当观看数。

// CountByType 各类型的库存条数、观看人次 (人 × 作品) 与收藏数。
func (r *Repository) CountByType(ctx context.Context) ([]TypeStatRow, error) {
	out := make([]TypeStatRow, 0, len(mediaTables))
	for _, t := range mediaTables {
		viewExpr := "(SELECT COUNT(DISTINCT user_id, media_id) FROM history WHERE media_type = ?)"
		args := []any{t.Type, t.Type}
		if !t.InHistory {
			viewExpr = "0"
			args = []any{t.Type}
		}
		row := TypeStatRow{MediaType: t.Type}
		q := fmt.Sprintf(
			"SELECT (SELECT COUNT(*) FROM `%s`), %s, (SELECT COUNT(*) FROM favorites WHERE media_type = ?)",
			t.Table, viewExpr,
		)
		if err := r.db.WithContext(ctx).Raw(q, args...).
			Row().Scan(&row.TotalItems, &row.ViewSum, &row.FavoriteSum); err != nil {
			return nil, fmt.Errorf("统计 %s 失败: %w", t.Type, err)
		}
		out = append(out, row)
	}
	return out, nil
}

type TotalsRow struct {
	Users     int64
	Favorites int64
	History   int64
}

func (r *Repository) CountTotals(ctx context.Context) (TotalsRow, error) {
	var row TotalsRow
	err := r.db.WithContext(ctx).Raw(
		"SELECT (SELECT COUNT(*) FROM admin_accounts), (SELECT COUNT(*) FROM favorites), (SELECT COUNT(*) FROM history)",
	).Row().Scan(&row.Users, &row.Favorites, &row.History)
	if err != nil {
		return row, fmt.Errorf("统计总量失败: %w", err)
	}
	return row, nil
}

type RecentRow struct {
	MediaType string
	ID        int64
	Title     string
	// CoverPath 库里存的相对路径; 空 = 没有封面
	CoverPath string
	CreatedAt time.Time
}

// ListRecent 取各类型最近入库, 合并后按时间倒序截断。
//
// 每类一个小查询 + Go 侧归并, 而不是一个巨型 UNION: 每个子查询都能吃到
// created_at 的索引 LIMIT, 且不用为各表标题列名差异写 CASE。
func (r *Repository) ListRecent(ctx context.Context, limit int) ([]RecentRow, error) {
	return r.listRecentIn(ctx, mediaTables, limit)
}

// listRecentIn ListRecent 的本体, 表清单由调用方给 (落库测试只建了部分媒体表)。
func (r *Repository) listRecentIn(ctx context.Context, tables []mediaTable, limit int) ([]RecentRow, error) {
	all := make([]RecentRow, 0, limit*2)
	for _, t := range tables {
		var rows []RecentRow
		q := fmt.Sprintf(
			"SELECT '%s' AS media_type, m.id, COALESCE(m.`%s`,'') AS title, %s AS cover_path, m.created_at FROM `%s` m ORDER BY m.created_at DESC, m.id DESC LIMIT ?",
			t.Type, t.TitleCol, t.coverExpr(), t.Table,
		)
		if err := r.db.WithContext(ctx).Raw(q, limit).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("查询 %s 最近入库失败: %w", t.Type, err)
		}
		// 先换成真实时刻再合并排序: 各表列类型不同 (见 mediaTable.CreatedAtIsTimestamp), 不换算的 datetime 早 9 小时, 跨类型的先后也会错。
		if !t.CreatedAtIsTimestamp {
			for i := range rows {
				rows[i].CreatedAt = gormdb.DatetimeUTC(rows[i].CreatedAt)
			}
		}
		all = append(all, rows...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// ============ 观看趋势 ============

type TrendRow struct {
	Date        string
	PlayCount   int64
	ActiveUsers int64
}

func (r *Repository) WatchTrend(ctx context.Context, since time.Time, mediaType string) ([]TrendRow, error) {
	q := "SELECT DATE_FORMAT(played_at,'%Y-%m-%d') AS date, COUNT(*) AS play_count, COUNT(DISTINCT user_id) AS active_users FROM history WHERE played_at >= ?"
	args := []any{since}
	if mediaType != "" {
		q += " AND media_type = ?"
		args = append(args, mediaType)
	}
	q += " GROUP BY 1 ORDER BY 1"
	var rows []TrendRow
	if err := r.db.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询观看趋势失败: %w", err)
	}
	return rows, nil
}

// ============ 排行 ============

type RankRow struct {
	ID            int64
	Title         string
	CoverURL      string
	ViewCount     int64
	FavoriteCount int64
}

// 排行里的两个数: 看过的人数 (v) 与收藏数 (f), 都按作品聚合后 LEFT JOIN 回媒体表。
const (
	rankViewExpr     = "COALESCE(v.n, 0)"
	rankFavoriteExpr = "COALESCE(f.n, 0)"
)

// orderExprs 把排序维度翻译成 SQL。conversion 用 NULLIF 防除零 —
// 观看人数为 0 时表达式为 NULL, MySQL 的 DESC 把 NULL 排最后, 正合语义。
var orderExprs = map[string]string{
	"view":       rankViewExpr + " DESC",
	"favorite":   rankFavoriteExpr + " DESC",
	"conversion": rankFavoriteExpr + " / NULLIF(" + rankViewExpr + ", 0) DESC",
}

func (r *Repository) ContentRanking(ctx context.Context, mediaType, order string, limit int) ([]RankRow, error) {
	t, err := lookupMediaTable(mediaType)
	if err != nil {
		return nil, err
	}
	expr, ok := orderExprs[order]
	if !ok {
		return nil, fmt.Errorf("未知的排序维度: %s", order)
	}
	viewJoin := "LEFT JOIN (SELECT media_id, COUNT(DISTINCT user_id) AS n FROM history WHERE media_type = ? GROUP BY media_id) v ON v.media_id = m.id"
	args := []any{t.Type, t.Type, limit}
	if !t.InHistory {
		// 不记 history 的类型没有观看人数, 观看 / 转化率榜无意义, 回落收藏榜
		viewJoin = "LEFT JOIN (SELECT NULL AS media_id, 0 AS n) v ON FALSE"
		args = []any{t.Type, limit}
		expr = orderExprs["favorite"]
	}
	q := fmt.Sprintf(
		"SELECT m.id, COALESCE(m.`%s`,'') AS title, %s AS cover_url, "+
			"%s AS view_count, %s AS favorite_count FROM `%s` m "+
			"%s "+
			"LEFT JOIN (SELECT media_id, COUNT(*) AS n FROM favorites WHERE media_type = ? GROUP BY media_id) f ON f.media_id = m.id "+
			"ORDER BY %s, m.id DESC LIMIT ?",
		t.TitleCol, t.coverExpr(), rankViewExpr, rankFavoriteExpr, t.Table, viewJoin, expr,
	)
	var rows []RankRow
	if err := r.db.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 排行失败: %w", mediaType, err)
	}
	return rows, nil
}

// ============ 标签热度 ============

type TagHeatRow struct {
	TagID            int64
	TagName          string
	ItemCount        int64
	WatchedItemCount int64
	PlayCount        int64
}

func (r *Repository) TagHeat(ctx context.Context, mediaType string) ([]TagHeatRow, error) {
	t, err := lookupMediaTable(mediaType)
	if err != nil {
		return nil, err
	}
	if t.TagTable == "" {
		return nil, fmt.Errorf("%s 没有标签体系", mediaType)
	}
	// LEFT JOIN history: 没被看过的 tag 也要出现 (item_count>0, play_count=0),
	// "库存 vs 消费"的对照正需要这些行。
	q := fmt.Sprintf(`
SELECT t.id AS tag_id, t.name AS tag_name,
       COUNT(DISTINCT mt.%s)  AS item_count,
       COUNT(DISTINCT h.media_id) AS watched_item_count,
       COUNT(h.id) AS play_count
FROM tags t
JOIN %s mt ON mt.tag_id = t.id
LEFT JOIN history h ON h.media_type = '%s' AND h.media_id = mt.%s
GROUP BY t.id, t.name
ORDER BY play_count DESC, item_count DESC`,
		t.TagFK, t.TagTable, t.Type, t.TagFK,
	)
	var rows []TagHeatRow
	if err := r.db.WithContext(ctx).Raw(q).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 标签热度失败: %w", mediaType, err)
	}
	return rows, nil
}

// ============ 观看深度 ============

type CoverageRow struct {
	MediaType    string
	TotalItems   int64
	WatchedItems int64
}

func (r *Repository) Coverage(ctx context.Context) ([]CoverageRow, error) {
	// 被看过的作品数: 一次分组查询拿全
	var watched []struct {
		MediaType string
		N         int64
	}
	if err := r.db.WithContext(ctx).
		Raw("SELECT media_type, COUNT(DISTINCT media_id) AS n FROM history GROUP BY media_type").
		Scan(&watched).Error; err != nil {
		return nil, fmt.Errorf("查询消费覆盖失败: %w", err)
	}
	wm := map[string]int64{}
	for _, w := range watched {
		wm[w.MediaType] = w.N
	}
	out := make([]CoverageRow, 0, len(mediaTables))
	for _, t := range mediaTables {
		var total int64
		if err := r.db.WithContext(ctx).
			Raw(fmt.Sprintf("SELECT COUNT(*) FROM `%s`", t.Table)).
			Row().Scan(&total); err != nil {
			return nil, fmt.Errorf("统计 %s 库存失败: %w", t.Type, err)
		}
		out = append(out, CoverageRow{MediaType: t.Type, TotalItems: total, WatchedItems: wm[t.Type]})
	}
	return out, nil
}

type CompletionRow struct {
	Completed int64
	AboveHalf int64
	BelowHalf int64
}

func (r *Repository) Completion(ctx context.Context, mediaType string) (CompletionRow, error) {
	q := `SELECT
  COALESCE(SUM(is_completed = 1), 0),
  COALESCE(SUM(is_completed = 0 AND progress_percent >= 50), 0),
  COALESCE(SUM(is_completed = 0 AND (progress_percent < 50 OR progress_percent IS NULL)), 0)
FROM history`
	args := []any{}
	if mediaType != "" {
		q += " WHERE media_type = ?"
		args = append(args, mediaType)
	}
	var row CompletionRow
	if err := r.db.WithContext(ctx).Raw(q, args...).
		Row().Scan(&row.Completed, &row.AboveHalf, &row.BelowHalf); err != nil {
		return row, fmt.Errorf("查询完播分布失败: %w", err)
	}
	return row, nil
}

type EpisodeDropRow struct {
	Episode   int32
	PlayCount int64
}

func (r *Repository) EpisodeDrop(ctx context.Context) ([]EpisodeDropRow, error) {
	var rows []EpisodeDropRow
	if err := r.db.WithContext(ctx).Raw(
		"SELECT episode, COUNT(*) AS play_count FROM history WHERE media_type = 'anime' AND episode IS NOT NULL GROUP BY episode ORDER BY episode",
	).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询分集流失失败: %w", err)
	}
	return rows, nil
}

// ============ 用户活跃 ============

type UserActivityRow struct {
	// UserID 是 UUID 的标准 36 字符形式 (SQL 侧用 BIN_TO_UUID 转好)。
	UserID   string
	Username string
	// Permissions 是逗号分隔的权限串 (GROUP_CONCAT 的产物)。
	// ⭐ 空串表示【没有任何权限】—— 那是普通注册用户的正常状态,
	// ⛔ 不是"查询失败"也不是"还没加载"。
	Permissions   string
	Status        string
	LastLoginAt   *time.Time
	LoginCount    int64
	HistoryCount  int64
	FavoriteCount int64
	LastPlayedAt  *time.Time
}

func (r *Repository) UserActivity(ctx context.Context) ([]UserActivityRow, error) {
	// 相关子查询而非三路 JOIN: 用户量级个位数, 清晰 > 微观性能。
	var rows []UserActivityRow
	if err := r.db.WithContext(ctx).Raw(`
SELECT BIN_TO_UUID(u.id) AS user_id, u.username,
       COALESCE((SELECT GROUP_CONCAT(p.permission) FROM user_permissions p WHERE p.user_id = u.id), '') AS permissions,
       -- status 在新表里是 TINYINT (0=inactive 1=active 2=banned), 对外仍是字符串
       CASE u.status WHEN 1 THEN 'active' WHEN 2 THEN 'banned' ELSE 'inactive' END AS status,
       u.last_login_at,
       -- login_count 已从 users 搬到 user_stats (与 total_plays 同类的派生值)
       COALESCE((SELECT s.login_count FROM user_stats s WHERE s.user_id = u.id), 0) AS login_count,
       (SELECT COUNT(*) FROM history h  WHERE h.user_id = u.id) AS history_count,
       (SELECT COUNT(*) FROM favorites f WHERE f.user_id = u.id) AS favorite_count,
       (SELECT MAX(h.played_at) FROM history h WHERE h.user_id = u.id) AS last_played_at
FROM admin_accounts u ORDER BY u.id`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询用户活跃失败: %w", err)
	}
	return rows, nil
}
