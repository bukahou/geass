// service.go: admin 人员管理 BFF 编排层 (调 user.UserService admin RPC)。
//
// 全部端点需登录 + admin (role>=3): 网关 RESTAdminPrefixes 门禁先拦一道,
// 下游 user.UserService 各 RPC 再 requireAdmin 兜底 (防御纵深)。
// 用 client.NewMediaRequest 透传 ctx 里的 x-user-id 给下游 (下游据此判 caller 是否 admin)。
package admin

import (
	"context"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Service struct {
	user *client.UserClients
}

func NewService(user *client.UserClients) *Service {
	return &Service{user: user}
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

// GrantPermission 给目标用户授予一条权限。
//
// ⛔ 没有 "SetPermissions(列表)" —— 授予与撤销各是一次可审计的写操作。
// 用一个列表整体覆盖的话, 「谁在什么时候拿到了什么」就无从追溯,
// 而 user_permissions 的 granted_at / granted_by 存在的意义就是那个追溯。
func (s *Service) GrantPermission(ctx context.Context, targetUserID, permission string) error {
	_, err := s.user.User.GrantPermission(ctx, client.NewMediaRequest(ctx, &userv1.GrantPermissionRequest{
		TargetUserId: targetUserID,
		Permission:   permission,
	}))
	return err
}

// RevokePermission 撤销一条权限。⭐ 立即生效 —— 权限不在 token 里。
func (s *Service) RevokePermission(ctx context.Context, targetUserID, permission string) error {
	_, err := s.user.User.RevokePermission(ctx, client.NewMediaRequest(ctx, &userv1.RevokePermissionRequest{
		TargetUserId: targetUserID,
		Permission:   permission,
	}))
	return err
}

// SetStatus 封禁 / 开启目标用户 (active/inactive/banned)。
func (s *Service) SetStatus(ctx context.Context, targetUserID string, status string) error {
	_, err := s.user.User.BanUser(ctx, client.NewMediaRequest(ctx, &userv1.BanUserRequest{
		TargetUserId: targetUserID,
		Status:       status,
	}))
	return err
}
