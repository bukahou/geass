package admin

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
)

const suggestionLimit = 300 // 一个字段最多给多少个常用值

func lockClause(lock bool) string {
	if lock {
		return " FOR UPDATE"
	}
	return ""
}

// loadFieldValues 这些作品的几个字段现在的值 (写法见 workField.readExpr), 次序与 fields 相同; 不在片库的没有。
// lock 只在事务里用: 读到的是已提交的最新值, 并锁住这些行直到事务结束; 按编号的次序锁, 两批有重叠时不互相等。
func (r *Repository) loadFieldValues(ctx context.Context, t mediaTable, ids []int64, fields []workField, lock bool) (map[int64][]string, error) {
	cols := []string{"m.id"}
	for _, f := range fields {
		cols = append(cols, f.readExpr())
	}
	q := fmt.Sprintf("SELECT %s FROM `%s` m WHERE m.id IN ? ORDER BY m.id", strings.Join(cols, ", "), t.Table) + lockClause(lock)
	fail := func(err error) (map[int64][]string, error) {
		return nil, fmt.Errorf("查询 %s 的资料失败: %w", t.Type, err)
	}
	rows, err := r.db.WithContext(ctx).Raw(q, ids).Rows()
	if err != nil {
		return fail(err)
	}
	defer func() { _ = rows.Close() }()
	out := make(map[int64][]string, len(ids))
	for rows.Next() {
		var id int64
		values := make([]string, len(fields))
		dest := []any{&id}
		for i := range values {
			dest = append(dest, &values[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return fail(err)
		}
		out[id] = values
	}
	if err := rows.Err(); err != nil {
		return fail(err)
	}
	return out, nil
}

// updateWorkColumns 把这些作品的几列写成同样的值。
//
// ⚠️ updated_at 显式写回原值: 各媒体表的这一列「任何修改都自动更新」, 而主站拿它当「站内最近更新」显示; 改资料不是出新集。
func (r *Repository) updateWorkColumns(ctx context.Context, t mediaTable, ids []int64, columns []columnValue) error {
	var (
		sets []string
		args []any
	)
	for _, c := range columns {
		sets = append(sets, "`"+c.Column+"` = ?")
		args = append(args, c.Value)
	}
	sets = append(sets, "updated_at = updated_at")
	q := fmt.Sprintf("UPDATE `%s` SET %s WHERE id IN ?", t.Table, strings.Join(sets, ", "))
	if err := r.db.WithContext(ctx).Exec(q, append(args, ids)...).Error; err != nil {
		return fmt.Errorf("保存 %s 的资料失败: %w", t.Type, err)
	}
	return nil
}

type suggestionRow struct {
	Field string
	Value string
	Uses  int64
}

// listSuggestions 这几个字段在片库里已经在用的值, 用得多的在前。
func (r *Repository) listSuggestions(ctx context.Context, t mediaTable, fields []workField) (map[string][]string, error) {
	var parts []string
	for _, f := range fields {
		if f.Suggest {
			parts = append(parts, fmt.Sprintf("(SELECT '%[1]s' AS field, m.`%[1]s` AS value, COUNT(*) AS uses FROM `%[2]s` m WHERE m.`%[1]s` <> '' GROUP BY m.`%[1]s` ORDER BY uses DESC, value LIMIT %[3]d)", f.Key, t.Table, suggestionLimit))
		}
	}
	if len(parts) == 0 {
		return nil, nil
	}
	var rows []suggestionRow
	if err := r.db.WithContext(ctx).Raw(strings.Join(parts, " UNION ALL ")).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 的常用值失败: %w", t.Type, err)
	}
	// 合并之后数据库不保证次序
	slices.SortStableFunc(rows, func(a, b suggestionRow) int {
		return cmp.Or(cmp.Compare(b.Uses, a.Uses), strings.Compare(a.Value, b.Value))
	})
	out := map[string][]string{}
	for _, row := range rows {
		out[row.Field] = append(out[row.Field], row.Value)
	}
	return out, nil
}
