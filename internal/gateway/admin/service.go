// service.go: admin 人员管理 BFF 编排层 (调 user.UserService admin RPC)。
//
// 全部端点需登录 + admin (role>=3): 网关 RESTAdminPrefixes 门禁先拦一道,
// 下游 user.UserService 各 RPC 再 requireAdmin 兜底 (防御纵深)。
// 用 client.NewMediaRequest 透传 ctx 里的 x-user-id 给下游 (下游据此判 caller 是否 admin)。
package admin

import (
	"context"
	"log/slog"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Service struct {
	user   *client.UserClients
	logger *slog.Logger
}

func NewService(user *client.UserClients, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{user: user, logger: logger}
}

// ListUsers 分页列出所有用户 (无密码)。statusFilter 留空=全部。
func (s *Service) ListUsers(ctx context.Context, page, pageSize int32, statusFilter string) (*userv1.UserPage, error) {
	resp, err := s.user.User.ListUsers(ctx, client.NewMediaRequest(ctx, &userv1.ListUsersRequest{
		Page:         page,
		PageSize:     pageSize,
		StatusFilter: statusFilter,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

// UpdateRole 调整目标用户权限档位 (1=普通/2=VIP/3=管理员)。
func (s *Service) UpdateRole(ctx context.Context, targetUserID int64, role int32) error {
	_, err := s.user.User.UpdateRole(ctx, client.NewMediaRequest(ctx, &userv1.UpdateRoleRequest{
		TargetUserId: targetUserID,
		Role:         role,
	}))
	return err
}

// SetStatus 封禁 / 开启目标用户 (active/inactive/banned)。
func (s *Service) SetStatus(ctx context.Context, targetUserID int64, status string) error {
	_, err := s.user.User.BanUser(ctx, client.NewMediaRequest(ctx, &userv1.BanUserRequest{
		TargetUserId: targetUserID,
		Status:       status,
	}))
	return err
}
