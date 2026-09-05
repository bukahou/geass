package repository

import (
	"context"
	"errors"
	"github.com/bukahou/geass-v3/pkg/binuuid"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/user/model"
)

// UserRepository 封装 users 表的数据访问。
type UserRepository interface {
	GetByID(ctx context.Context, id binuuid.ID) (*model.User, error)
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	GetByEmail(ctx context.Context, email string) (*model.User, error)
	ExistsByUsername(ctx context.Context, username string) (bool, error)
	ExistsByEmail(ctx context.Context, email string) (bool, error)

	Insert(ctx context.Context, u *model.User) error
	UpdateInfo(ctx context.Context, id binuuid.ID, name, email string) error
	UpdatePassword(ctx context.Context, id binuuid.ID, hashedPassword string) error
	UpdateRole(ctx context.Context, id binuuid.ID, role int32) error
	UpdateStatus(ctx context.Context, id binuuid.ID, status model.Status) error
	UpdateEmailVerified(ctx context.Context, id binuuid.ID, verified bool) error
	UpdateLastLogin(ctx context.Context, id binuuid.ID) error // 同时 login_count +1

	// admin 用
	ListAll(ctx context.Context, offset, limit int, statusFilter string) ([]*model.User, int64, error)
}

type userRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{db: db}
}

// ============ 查询 ============

func (r *userRepository) GetByID(ctx context.Context, id binuuid.ID) (*model.User, error) {
	var u model.User
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	var u model.User
	err := r.db.WithContext(ctx).Where("username = ?", username).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	err := r.db.WithContext(ctx).Where("email = ?", email).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) ExistsByUsername(ctx context.Context, username string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.User{}).Where("username = ?", username).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *userRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.User{}).Where("email = ?", email).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ============ 新增 / 更新 ============

func (r *userRepository) Insert(ctx context.Context, u *model.User) error {
	return r.db.WithContext(ctx).Create(u).Error
}

func (r *userRepository) UpdateInfo(ctx context.Context, id binuuid.ID, name, email string) error {
	return r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"name":  name,
			"email": email,
		}).Error
}

func (r *userRepository) UpdatePassword(ctx context.Context, id binuuid.ID, hashedPassword string) error {
	return r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		Update("password", hashedPassword).Error
}

func (r *userRepository) UpdateRole(ctx context.Context, id binuuid.ID, role int32) error {
	return r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		Update("role", role).Error
}

func (r *userRepository) UpdateStatus(ctx context.Context, id binuuid.ID, status model.Status) error {
	return r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		Update("status", status).Error
}

func (r *userRepository) UpdateEmailVerified(ctx context.Context, id binuuid.ID, verified bool) error {
	return r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		Update("email_verified", verified).Error
}

func (r *userRepository) UpdateLastLogin(ctx context.Context, id binuuid.ID) error {
	return r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"last_login_at": gorm.Expr("NOW()"),
			"login_count":   gorm.Expr("login_count + 1"),
		}).Error
}

// ============ admin ============

func (r *userRepository) ListAll(ctx context.Context, offset, limit int, statusFilter string) ([]*model.User, int64, error) {
	base := r.db.WithContext(ctx).Model(&model.User{})
	if statusFilter != "" {
		base = base.Where("status = ?", statusFilter)
	}

	var items []*model.User
	var total int64

	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := base.Session(&gorm.Session{}).
		Order("id DESC").
		Offset(offset).
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
