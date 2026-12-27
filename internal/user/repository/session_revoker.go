package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/gormdb"
	"github.com/bukahou/gokit/localauth"
)

// SessionRevoker 让身份内核踢本应用的会话: 改口令、找回、改邮箱、管理员踢人之后由它调。两种账号的会话在同一张表里,
// 这里不看账号种类 (封禁第三方账号走的也是它)。
type SessionRevoker struct {
	db       *gorm.DB
	sessions localauth.SessionStore
}

// NewSessionRevoker 构造。
func NewSessionRevoker(db *gorm.DB) *SessionRevoker {
	return &SessionRevoker{db: db, sessions: NewSessionStore(db)}
}

var _ localaccount.SessionRevoker = (*SessionRevoker)(nil)

// RevokeUserSessions 踢掉一个人的全部会话, 返回几条。
func (r *SessionRevoker) RevokeUserSessions(ctx context.Context, userID account.UserID) (int, error) {
	return retryOnConflict(func() (int, error) { return r.sessions.RevokeAllByUser(ctx, string(userID)) })
}

// RevokeOtherSessions 踢掉一个人除 keepSessionID 之外的全部会话。
func (r *SessionRevoker) RevokeOtherSessions(ctx context.Context, userID account.UserID, keepSessionID string) (int, error) {
	return retryOnConflict(func() (int, error) { return r.sessions.RevokeOthersByUser(ctx, string(userID), keepSessionID) })
}

const revokeAttempts = 3

// retryOnConflict 与别的事务撞上时再来, 一共 revokeAttempts 次。
//
// ⭐ 真的会撞: 一个人的几台设备正在续期 (各改一行) 时踢掉他的全部会话 (一条语句改好几行), 锁的次序对不上就是死锁,
// 数据库挑一个报错。挑中踢会话的这一个而不重来的话, 内核到此为止、不再推吊销纪元 —— 封禁之后, 手里的令牌还能用到过期。
func retryOnConflict(revoke func() (int, error)) (n int, err error) {
	for range revokeAttempts {
		if n, err = revoke(); !gormdb.IsTransactionConflict(err) {
			break
		}
	}
	return n, err
}

// revokeBatch 登出所有人时每条语句最多改多少行: 一次改太多会撑大事务。
const revokeBatch = 1000

// RevokeSessionsCreatedBefore 踢掉所有人的、建立得早于 before 的会话 (登出所有人)。分批做, 每批各自提交;
// 中途出错返回已经踢掉的条数, 再调一次接着做。
func (r *SessionRevoker) RevokeSessionsCreatedBefore(ctx context.Context, before time.Time) (int, error) {
	total := 0
	for {
		n, err := retryOnConflict(func() (int, error) {
			res := r.db.WithContext(ctx).Exec("UPDATE user_sessions SET is_valid = 0 WHERE is_valid = 1 AND created_at < ? LIMIT ?", before, revokeBatch)
			return int(res.RowsAffected), res.Error
		})
		if err != nil {
			return total, fmt.Errorf("踢掉所有人的会话: %w", err)
		}
		if total += n; n < revokeBatch {
			return total, nil
		}
	}
}
