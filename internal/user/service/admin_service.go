// admin_service.go: 管理端操作 (用户列表 / 封禁)。
//
// 共用的 requireAdmin 仍留在 user_service.go —— UpdateRole 也要用它, 不属 admin 专有。
package service

import (
	"context"
	"github.com/bukahou/geass-v3/pkg/binuuid"

	"github.com/bukahou/geass-v3/internal/user/model"
)

// ============ admin ============

func (s *userService) ListUsers(ctx context.Context, callerUserID binuuid.ID, page, pageSize int, statusFilter string) (*UserPage, error) {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return nil, err
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	items, total, err := s.userRepo.ListAll(ctx, offset, pageSize, statusFilter)
	if err != nil {
		return nil, err
	}

	return &UserPage{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *userService) BanUser(ctx context.Context, callerUserID, targetUserID binuuid.ID, status string) error {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return err
	}

	st, ok := model.ParseStatus(status)
	if !ok {
		return ErrInvalidStatus
	}

	target, err := s.userRepo.GetByID(ctx, targetUserID)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrUserNotFound
	}

	if err := s.userRepo.UpdateStatus(ctx, targetUserID, st); err != nil {
		return err
	}

	// 被封禁时同步 revoke 所有 session
	if st == model.StatusBanned {
		_ = s.sessionRepo.RevokeAllByUserID(ctx, targetUserID)
	}
	return nil
}
