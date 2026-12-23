// Package operationlog 写后台的操作记录 (admin_operations 表): 谁、什么时候、对什么、做了什么、改前改后。
//
// 有好几个服务的写操作要记进同一张表, 所以放在 pkg。规则只有一条: 记录与它记的那次写在同一个事务里,
// 要么都在, 要么都不在 —— 走 Run。只有写的不是数据库时 (清缓存) 才先做后记, 走 Append。
package operationlog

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

const runAttempts = 3 // 与别的事务撞上时, 一共试几次

// ErrWriteDenied 连数据库的账号不能写。
var ErrWriteDenied = errors.New("没有保存: 后台连数据库的账号没有写权限")

// Target 一次操作里的一个对象, 与它改前改后的样子 (存成 JSON, 只写改到的部分)。
type Target struct {
	Type   string // 作品写媒体类型, 其余写对象的种类 (见 user_actions.go)
	ID     string
	Before any
	After  any
}

// Batch 一次操作: 谁、什么时候、做了什么、对哪些对象。
type Batch struct {
	ID      binuuid.ID
	Actor   binuuid.ID
	Action  string
	At      time.Time
	Targets []Target
}

// Run 在一个事务里做一次写, 并记下 apply 报上来的对象 (batch.Targets); 一个都没有就什么都不记。
// 与别的事务撞上时整个重来, 所以 apply 不能有事务以外的副作用。
//
// ⚠️ apply 要先锁住要改的行, 再取 batch.At: 等过别人的话, 记下的时间要在那个人之后, 操作记录按时间排才接得上。
func Run(ctx context.Context, db *gorm.DB, actor binuuid.ID, action string, apply func(tx *gorm.DB, batch *Batch) error) (Batch, error) {
	id, err := binuuid.New()
	if err != nil {
		return Batch{}, fmt.Errorf("生成操作编号失败: %w", err)
	}
	var batch Batch
	for attempt := 1; ; attempt++ {
		batch = Batch{ID: id, Actor: actor, Action: action}
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := apply(tx, &batch); err != nil {
				return err
			}
			return insert(ctx, tx, batch)
		})
		if err == nil || attempt == runAttempts || !gormdb.IsTransactionConflict(err) {
			break
		}
	}
	if gormdb.IsWriteDenied(err) {
		slog.ErrorContext(ctx, "没有保存: 连库账号没有写权限", "action", action, "err", err)
		return Batch{}, ErrWriteDenied
	}
	if err != nil {
		return Batch{}, err
	}
	return batch, nil
}

// Append 记一次已经做完的操作 (写的不是数据库, 放不进同一个事务)。返回错误 = 做了但没记上, 调用方要说出来。
func Append(ctx context.Context, db *gorm.DB, actor binuuid.ID, action string, at time.Time, targets ...Target) error {
	id, err := binuuid.New()
	if err != nil {
		return fmt.Errorf("生成操作编号失败: %w", err)
	}
	return insert(ctx, db, Batch{ID: id, Actor: actor, Action: action, At: at, Targets: targets})
}

// insert 写记录, 每个对象一行。
func insert(ctx context.Context, tx *gorm.DB, b Batch) error {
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
