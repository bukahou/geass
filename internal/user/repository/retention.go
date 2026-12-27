package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// RetentionRule 是一张要定期清理的表: 「早于 cutoff 的哪些行该删」。
//
// 条件里的每个 ? 都代入同一个 cutoff。表名与条件都是代码里的常量, 不含外部输入。
type RetentionRule struct {
	Name  string // 日志里的名字
	Table string
	Where string
}

// purgeBatch 每条 DELETE 最多删多少行: 一次删太多会撑大事务, 在 TiDB 上还可能撞事务大小上限。
const purgeBatch = 1000

// Purge 分批删除满足条件的行, 返回删除总数。ctx 结束时停在当前批次之后。
func (r RetentionRule) Purge(ctx context.Context, db *gorm.DB, cutoff time.Time) (int64, error) {
	n := countPlaceholders(r.Where)
	args := make([]any, 0, n+1)
	for range n {
		args = append(args, cutoff)
	}
	args = append(args, purgeBatch)
	q := fmt.Sprintf("DELETE FROM `%s` WHERE %s LIMIT ?", r.Table, r.Where)

	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		res := db.WithContext(ctx).Exec(q, args...)
		if res.Error != nil {
			return total, fmt.Errorf("清理 %s 失败 (已删 %d): %w", r.Table, total, res.Error)
		}
		total += res.RowsAffected
		if res.RowsAffected < purgeBatch {
			return total, nil
		}
	}
}

func countPlaceholders(where string) int {
	n := 0
	for _, c := range where {
		if c == '?' {
			n++
		}
	}
	return n
}

// 已经不再写的表: 登录失败计数与验证码换成了身份内核自己的 (它自己清)。这几张只剩旧数据, 清完就空了, 之后删表。
const (
	retiredFailuresByAccount = "login_failures_account"
	retiredFailuresByIP      = "login_failures_ip"
	retiredVerifications     = "verification_tokens"
)

// RetiredFailures 旧的登录失败计数 (键里有别人提交的登录名, 不能一直留着)。
func RetiredFailures() []RetentionRule {
	return []RetentionRule{FailureRetention(retiredFailuresByAccount), FailureRetention(retiredFailuresByIP)}
}

// RetiredVerifications 旧的验证码。
func RetiredVerifications() RetentionRule { return VerificationRetention(retiredVerifications) }

// FailureRetention 登录失败计数: 最后一次失败早于 cutoff 的行。
func FailureRetention(table string) RetentionRule {
	return RetentionRule{Name: "登录失败计数(" + table + ")", Table: table, Where: "last_fail_at < ?"}
}

// VerificationRetention 验证码: 过期早于 cutoff 的行 (用没用过都一样, 过期后不再有任何用途)。
func VerificationRetention(table string) RetentionRule {
	return RetentionRule{Name: "验证码", Table: table, Where: "expires_at < ?"}
}

// SessionRetention 会话: 已失效且最后活动早于 cutoff, 或过期早于 cutoff 的行。
//
// 删掉之后再拿它的 refresh token 来续期, 结果与失效 / 过期时一样是拒绝。
func SessionRetention(table string) RetentionRule {
	return RetentionRule{Name: "失效会话", Table: table, Where: "(is_valid = 0 AND last_active_at < ?) OR expires_at < ?"}
}

// MailDeliveryRetention 寄信的记录: 寄的时刻早于 cutoff 的行。
func MailDeliveryRetention(table string) RetentionRule {
	return RetentionRule{Name: "寄信记录", Table: table, Where: "sent_at < ?"}
}

// LoginRetention 登录历史: 登录时间早于 cutoff 的行 (用户在登录记录页看得到, 保留期单独配置)。
func LoginRetention(table string) RetentionRule {
	return RetentionRule{Name: "登录历史", Table: table, Where: "login_time < ?"}
}
