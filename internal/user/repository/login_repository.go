package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
)

// LoginRepository 写 user_logins 表 (登录日志); 读在后台的登录记录 (AccountAdminRepository)。
type LoginRepository interface {
	Insert(ctx context.Context, r *model.LoginRecord) error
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
