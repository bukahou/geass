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

// RecentRow 最近入库的一部作品。
type RecentRow struct {
	MediaType string
	ID        int64
	Title     string
	// CoverPath 库里存的相对路径; 空 = 没有封面
	CoverPath string
	CreatedAt time.Time
}

// listRecentIn 取 tables 里各类型最近入库的作品, 合并后按时间倒序截断。
//
// 每类一个小查询 + Go 侧归并, 而不是一个巨型 UNION: 每个子查询都能吃到
// created_at 的索引 LIMIT, 且不用为各表标题列名差异写 CASE。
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
