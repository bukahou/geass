// admin_service.go: 管理端的用户列表 (iOS 与旧后台在用)。授权、封禁与新后台的各页见 account_admin.go。
package service

import (
	"context"

	"github.com/bukahou/geass/pkg/binuuid"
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
	// 单页上限: 人员管理按页取 (前端每页 50); 更大的请求按上限取, 不报错
	if pageSize > 100 {
		pageSize = 100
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
