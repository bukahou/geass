package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/gormdb"
)

// 后台的每一次写都记一条 (admin_operations), 与它记的那次写放在同一个事务里: 要么都在, 要么都不在。
// ⚠️ 写库一律走 runOperation, ⛔ 不自己开事务。

const operationAttempts = 3 // 与别的事务撞上时, 一共试几次

// ErrWriteDenied 后台连数据库的账号不能写。
var ErrWriteDenied = errors.New("没有保存: 后台连数据库的账号没有写权限")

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

// runOperation 在一个事务里做一次写, 并记下 apply 报上来的对象 (batch.Targets); 一个都没有就什么都不记。
// 与别的事务撞上时整个重来。
//
// ⚠️ apply 要先锁住要改的行, 再取 batch.At: 等过别人的话, 记下的时间要在那个人之后, 操作记录按时间排才接得上。
func (r *Repository) runOperation(ctx context.Context, actor binuuid.ID, action string, apply func(tx *Repository, batch *operationBatch) error) (operationBatch, error) {
	id, err := binuuid.New()
	if err != nil {
		return operationBatch{}, fmt.Errorf("生成操作编号失败: %w", err)
	}
	var batch operationBatch
	for attempt := 1; ; attempt++ {
		batch = operationBatch{ID: id, Actor: actor, Action: action}
		err = r.db.WithContext(ctx).Transaction(func(db *gorm.DB) error {
			if err := apply(&Repository{db: db}, &batch); err != nil {
				return err
			}
			return recordOperation(ctx, db, batch)
		})
		if err == nil || attempt == operationAttempts || !gormdb.IsTransactionConflict(err) {
			break
		}
	}
	if gormdb.IsWriteDenied(err) {
		slog.ErrorContext(ctx, "没有保存: 连库账号没有写权限", "action", action, "err", err)
		return operationBatch{}, ErrWriteDenied
	}
	if err != nil {
		return operationBatch{}, err
	}
	return batch, nil
}

const refusedWorksListed = 5 // 不成立的作品最多点名几部

// nameRefused 把不成立的作品写成一句, 太多时只点前几部。
func nameRefused(refused []string) string {
	text := strings.Join(refused[:min(len(refused), refusedWorksListed)], "；")
	if more := len(refused) - refusedWorksListed; more > 0 {
		text += fmt.Sprintf("；还有 %d 部", more)
	}
	return text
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
