package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 后台的每一次写都记一条 (admin_operations)。
// ⚠️ 与它记的那次写放在同一个事务里: 要么都在, 要么都不在。

// operationTarget 一次操作里的一个对象, 与它改前改后的样子 (存成 JSON, 只写改到的部分)。
type operationTarget struct {
	Type   string // 作品写媒体类型, 其余写对象的种类
	ID     string
	Before any
	After  any
}

// operationBatch 一次操作: 谁、什么时候、做了什么、对哪些对象。
type operationBatch struct {
	ID      binuuid.ID
	Actor   binuuid.ID
	Action  string
	At      time.Time
	Targets []operationTarget
}

// recordOperation 记下一次操作, 每个对象一行。tx 必须是那次写所在的事务。
func recordOperation(ctx context.Context, tx *gorm.DB, b operationBatch) error {
	if len(b.Targets) == 0 {
		return nil
	}
	var (
		rows []string
		args []any
	)
	for _, t := range b.Targets {
		before, err := json.Marshal(t.Before)
		if err != nil {
			return fmt.Errorf("操作记录写不成 JSON: %w", err)
		}
		after, err := json.Marshal(t.After)
		if err != nil {
			return fmt.Errorf("操作记录写不成 JSON: %w", err)
		}
		rows = append(rows, "(?,?,?,?,?,?,?,?)")
		args = append(args, b.ID, b.Actor, b.Action, t.Type, t.ID, string(before), string(after), b.At)
	}
	err := tx.WithContext(ctx).Exec("INSERT INTO admin_operations (operation_id, actor_id, action, target_type, target_id, before_state, after_state, created_at) VALUES "+
		strings.Join(rows, ","), args...).Error
	if err != nil {
		return fmt.Errorf("记操作失败: %w", err)
	}
	return nil
}
