package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// SessionRepository 封装 user_sessions 表的数据访问。
//
// ⛔⛔ 这里【永远不会】再有"按 refresh token 明文查/吊销"这类方法。
//
// 2026-09-05 删掉过两个: GetByRefreshToken 与 RevokeByRefreshToken。
// 它们在批次二之后就没有调用方了, 但 SQL 里还写着 `refresh_token = ?` ——
// 而那一列已随本次变更从表里删除。留着它们不会立刻炸(GORM 只在执行时碰列,
// 而它们永不执行), ⚠️ 但下一个人看到接口里有 GetByRefreshToken 就会用,
// 编译过、运行 500。
//
// ⭐ 更根本的是: 明文 refresh token 现在【根本不入库】(只存 SHA-256),
// 所以"按明文查"这件事在数据上就不成立。会话的读写一律走
// localauth.SessionStore (实现在 session_store.go), 它的签名里没有
// 任何一个参数能接受明文 —— 那是刻意的。
type SessionRepository interface {
	Insert(ctx context.Context, s *model.Session) error

	// ListValidByUserID 取用户全部有效 session ("我的设备")。
	ListValidByUserID(ctx context.Context, userID binuuid.ID) ([]*model.Session, error)

	// Revoke 标记单个 session 失效 (is_valid=0)。
	Revoke(ctx context.Context, sessionID int64) (rowsAffected int64, err error)

	// FillDeviceInfoIfEmpty 仅当 device_info 为空时写入 (老会话补设备名; 已有的不覆盖)。
	FillDeviceInfoIfEmpty(ctx context.Context, sessionID int64, deviceInfo string) error

	// FindOrigin 这个人的这条会话是怎么登录来的; 没有这条、已失效、或没记过认证时刻时 found 为 false。
	FindOrigin(ctx context.Context, userID binuuid.ID, sessionID string) (origin SessionOrigin, found bool, err error)

	// MarkAuthenticated 把这个人这条会话的认证时刻改成 at (近期认证之后)。false = 没有这条、不是他的、或已经失效。
	MarkAuthenticated(ctx context.Context, userID binuuid.ID, sessionID string, at time.Time) (bool, error)
}

type sessionRepository struct {
	db *gorm.DB
}

func NewSessionRepository(db *gorm.DB) SessionRepository {
	return &sessionRepository{db: db}
}

func (r *sessionRepository) Insert(ctx context.Context, s *model.Session) error {
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *sessionRepository) ListValidByUserID(ctx context.Context, userID binuuid.ID) ([]*model.Session, error) {
	var items []*model.Session
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND is_valid = ? AND expires_at > NOW()", userID, true).
		Order("last_active_at DESC").
		Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *sessionRepository) Revoke(ctx context.Context, sessionID int64) (int64, error) {
	res := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND is_valid = ?", sessionID, true).
		Update("is_valid", false)

	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

func (r *sessionRepository) FindOrigin(ctx context.Context, userID binuuid.ID, sessionID string) (SessionOrigin, bool, error) {
	var row model.Session
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ? AND "+liveSession, sessionID, userID, time.Now()).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return SessionOrigin{}, false, nil
	}
	if err != nil {
		return SessionOrigin{}, false, fmt.Errorf("读会话的来历: %w", err)
	}
	if row.AuthenticatedAt == nil {
		return SessionOrigin{}, false, nil
	}
	origin := SessionOrigin{AuthenticatedAt: *row.AuthenticatedAt}
	if row.Upstream != nil {
		origin.Upstream = *row.Upstream
	}
	return origin, true, nil
}

func (r *sessionRepository) MarkAuthenticated(ctx context.Context, userID binuuid.ID, sessionID string, at time.Time) (bool, error) {
	live := func() *gorm.DB {
		return r.db.WithContext(ctx).Model(&model.Session{}).Where("id = ? AND user_id = ? AND "+liveSession, sessionID, userID, time.Now())
	}
	res := live().Updates(map[string]any{
		"authenticated_at": wholeSecond(at),
		// ⚠️ 必须显式写回原值: 列上有 ON UPDATE CURRENT_TIMESTAMP, 而续期的重用宽限按它算「什么时候换下的」, 推后它就延长了宽限
		"last_active_at": gorm.Expr("last_active_at"),
	})
	if res.Error != nil {
		return false, fmt.Errorf("写回会话的认证时刻: %w", res.Error)
	}
	if res.RowsAffected > 0 {
		return true, nil
	}
	// 0 行也可能是值没变 (同一秒里认证了两次)
	var n int64
	if err := live().Count(&n).Error; err != nil {
		return false, fmt.Errorf("写回会话的认证时刻: %w", err)
	}
	return n > 0, nil
}

func (r *sessionRepository) FillDeviceInfoIfEmpty(ctx context.Context, sessionID int64, deviceInfo string) error {
	// ⭐ 条件写在同一条 UPDATE 里: 已有名字的会话 0 行受影响, 不需要先查再写。
	// ⚠️ device_info 列可为 NULL —— 空串与 NULL 都算"没有"。
	return r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND (device_info = '' OR device_info IS NULL)", sessionID).
		Update("device_info", deviceInfo).Error
}
