package repository

import (
	"context"
	"errors"
	"github.com/bukahou/geass-v3/pkg/binuuid"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/user/model"
)

// SessionRepository 封装 user_sessions 表的数据访问。
type SessionRepository interface {
	Insert(ctx context.Context, s *model.Session) error

	// GetByRefreshToken 查 refresh_token 对应的 valid session (过期或失效返 nil)。
	GetByRefreshToken(ctx context.Context, refreshToken string) (*model.Session, error)

	// ListValidByUserID 取用户全部有效 session ("我的设备")。
	ListValidByUserID(ctx context.Context, userID binuuid.ID) ([]*model.Session, error)

	// Revoke 标记单个 session 失效 (is_valid=0)。
	Revoke(ctx context.Context, sessionID int64) (rowsAffected int64, err error)

	// RevokeByRefreshToken 用 refresh_token 直接失效 (Logout 用)。
	RevokeByRefreshToken(ctx context.Context, refreshToken string) (rowsAffected int64, err error)

	// RevokeAllByUserID 失效用户全部 session ("全部登出")。
	RevokeAllByUserID(ctx context.Context, userID binuuid.ID) error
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

func (r *sessionRepository) GetByRefreshToken(ctx context.Context, refreshToken string) (*model.Session, error) {
	var s model.Session
	err := r.db.WithContext(ctx).
		Where("refresh_token = ? AND is_valid = ? AND expires_at > NOW()", refreshToken, true).
		Take(&s).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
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

func (r *sessionRepository) RevokeByRefreshToken(ctx context.Context, refreshToken string) (int64, error) {
	res := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("refresh_token = ? AND is_valid = ?", refreshToken, true).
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
