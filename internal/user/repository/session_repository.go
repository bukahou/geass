package repository

import (
	"context"
	"github.com/bukahou/geass/pkg/binuuid"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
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

	// RevokeAllByUserID 失效用户全部 session ("全部登出")。
	RevokeAllByUserID(ctx context.Context, userID binuuid.ID) error

	// FillDeviceInfoIfEmpty 仅当 device_info 为空时写入 (老会话补设备名; 已有的不覆盖)。
	FillDeviceInfoIfEmpty(ctx context.Context, sessionID int64, deviceInfo string) error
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

func (r *sessionRepository) RevokeAllByUserID(ctx context.Context, userID binuuid.ID) error {
	return r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("user_id = ? AND is_valid = ?", userID, true).
		Update("is_valid", false).Error
}

func (r *sessionRepository) FillDeviceInfoIfEmpty(ctx context.Context, sessionID int64, deviceInfo string) error {
	// ⭐ 条件写在同一条 UPDATE 里: 已有名字的会话 0 行受影响, 不需要先查再写。
	// ⚠️ device_info 列可为 NULL —— 空串与 NULL 都算"没有"。
	return r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND (device_info = '' OR device_info IS NULL)", sessionID).
		Update("device_info", deviceInfo).Error
}
