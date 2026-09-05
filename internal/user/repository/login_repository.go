package repository

import (
	"context"
	"github.com/bukahou/geass-v3/pkg/binuuid"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/user/model"
)

// LoginRepository 封装 user_logins 表 (登录日志)。
type LoginRepository interface {
	Insert(ctx context.Context, r *model.LoginRecord) error
	ListByUserID(ctx context.Context, userID binuuid.ID, offset, limit int) ([]*model.LoginRecord, int64, error)
}

type loginRepository struct {
	db *gorm.DB
}

func NewLoginRepository(db *gorm.DB) LoginRepository {
	return &loginRepository{db: db}
}

func (r *loginRepository) Insert(ctx context.Context, rec *model.LoginRecord) error {
	return r.db.WithContext(ctx).Create(rec).Error
}

func (r *loginRepository) ListByUserID(ctx context.Context, userID binuuid.ID, offset, limit int) ([]*model.LoginRecord, int64, error) {
	base := r.db.WithContext(ctx).Model(&model.LoginRecord{}).Where("user_id = ?", userID)

	var items []*model.LoginRecord
	var total int64

	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := base.Session(&gorm.Session{}).
		Order("login_time DESC").
		Offset(offset).
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
