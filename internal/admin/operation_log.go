package admin

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/operationlog"
)

// 后台的每一次写都记一条 (admin_operations), 与它记的那次写放在同一个事务里 (见 pkg/operationlog)。
// ⚠️ 写库一律走 runOperation, ⛔ 不自己开事务。

type (
	operationTarget = operationlog.Target
	operationBatch  = operationlog.Batch
)

// ErrWriteDenied 后台连数据库的账号不能写。
var ErrWriteDenied = operationlog.ErrWriteDenied

// runOperation 在一个事务里做一次写并记下来, 规则见 operationlog.Run。
func (r *Repository) runOperation(ctx context.Context, actor binuuid.ID, action string, apply func(tx *Repository, batch *operationBatch) error) (operationBatch, error) {
	return operationlog.Run(ctx, r.db, actor, action, func(db *gorm.DB, batch *operationBatch) error {
		return apply(&Repository{db: db}, batch)
	})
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
