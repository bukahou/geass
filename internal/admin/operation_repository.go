package admin

import (
	"context"
	"fmt"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 操作记录的查询。一次批量操作每个对象一行, 用 operation_id 归到一起, 合并在 SQL 里做。

// operationHead 一次操作。
type operationHead struct {
	OperationID binuuid.ID
	ActorID     binuuid.ID
	Action      string
	At          time.Time
	Subjects    int64
}

// operationRow 一次操作里的一个对象。
type operationRow struct {
	OperationID binuuid.ID
	Action      string
	TargetType  string
	TargetID    string
	BeforeState string
	AfterState  string
}

// actionFilter actions 为空 = 不限。
func actionFilter(actions []string) (string, []any) {
	if len(actions) == 0 {
		return "", nil
	}
	return " WHERE action IN ?", []any{actions}
}

func (r *Repository) CountOperations(ctx context.Context, actions []string) (int64, error) {
	var n int64
	where, args := actionFilter(actions)
	if err := r.db.WithContext(ctx).Raw("SELECT COUNT(DISTINCT operation_id) FROM admin_operations"+where, args...).Scan(&n).Error; err != nil {
		return 0, fmt.Errorf("统计操作记录失败: %w", err)
	}
	return n, nil
}

// ListOperations 新的在前。按时间排, ⛔ 不按自增编号 (见 admin_operations.created_at 的说明)。
func (r *Repository) ListOperations(ctx context.Context, actions []string, offset, limit int) ([]operationHead, error) {
	where, args := actionFilter(actions)
	var rows []operationHead
	err := r.db.WithContext(ctx).Raw("SELECT operation_id, MIN(actor_id) AS actor_id, MIN(action) AS action, MAX(created_at) AS at, COUNT(*) AS subjects FROM admin_operations"+where+
		" GROUP BY operation_id ORDER BY at DESC, operation_id DESC LIMIT ? OFFSET ?", append(args, limit, offset)...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询操作记录失败: %w", err)
	}
	return rows, nil
}

const operationRowColumns = "operation_id, action, target_type, target_id, COALESCE(before_state,'null') AS before_state, COALESCE(after_state,'null') AS after_state"

// ListOperationSamples 每次操作的前几个对象。
func (r *Repository) ListOperationSamples(ctx context.Context, ids []binuuid.ID, perOperation int) (map[binuuid.ID][]operationRow, error) {
	out := map[binuuid.ID][]operationRow{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []operationRow
	err := r.db.WithContext(ctx).Raw("SELECT "+operationRowColumns+" FROM (SELECT o.*, ROW_NUMBER() OVER (PARTITION BY operation_id ORDER BY id) AS rn FROM admin_operations o WHERE operation_id IN ?) t WHERE rn <= ? ORDER BY operation_id, rn",
		ids, perOperation).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询操作的对象失败: %w", err)
	}
	for _, row := range rows {
		out[row.OperationID] = append(out[row.OperationID], row)
	}
	return out, nil
}

// ListOperationKeys 每次操作一共改到了哪几项 (改后 JSON 的键): 批量里各个对象改到的不一定相同。
func (r *Repository) ListOperationKeys(ctx context.Context, ids []binuuid.ID) (map[binuuid.ID][]string, error) {
	out := map[binuuid.ID][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		OperationID binuuid.ID
		FieldKeys   string
	}
	err := r.db.WithContext(ctx).Raw("SELECT DISTINCT operation_id, CAST(JSON_KEYS(after_state) AS CHAR) AS field_keys FROM admin_operations WHERE operation_id IN ?", ids).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询操作改到哪几项失败: %w", err)
	}
	for _, row := range rows {
		out[row.OperationID] = append(out[row.OperationID], decodeState[[]string](row.FieldKeys)...)
	}
	return out, nil
}

// GetOperationRows 一次操作的全部对象, 按写入的次序。没有这次操作给空。
func (r *Repository) GetOperationRows(ctx context.Context, id binuuid.ID) ([]operationRow, error) {
	var rows []operationRow
	if err := r.db.WithContext(ctx).Raw("SELECT "+operationRowColumns+" FROM admin_operations WHERE operation_id = ? ORDER BY id", id).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询操作的详情失败: %w", err)
	}
	return rows, nil
}
