// user_client.go 是 gateway BFF 调 user 服务的 Connect client。
//
// user 服务含 AuthService (登录/注册/刷新/登出) + UserService (profile/设置/会话)。
// 当前只接 AuthService 的公开端点; UserService (需登录态) 随鉴权中间件一起接。
package client

import (
	"connectrpc.com/connect"
	"context"
	"fmt"
	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"time"

	otelx "github.com/bukahou/geass-v3/pkg/otel"

	"github.com/bukahou/geass-v3/gen/user/v1/userv1connect"
)

// UserClients 聚合 user 服务的 Connect client。
type UserClients struct {
	Auth userv1connect.AuthServiceClient
	User userv1connect.UserServiceClient // profile / 设置 (需登录态, x-user-id metadata)
}

// NewUserClients 构造 user 下游 client。
func NewUserClients(baseURL string) *UserClients {
	httpClient := otelx.NewHTTPClient(10 * time.Second)
	return &UserClients{
		Auth: userv1connect.NewAuthServiceClient(httpClient, baseURL),
		User: userv1connect.NewUserServiceClient(httpClient, baseURL),
	}
}

// PermissionClient 供门禁中间件查用户权限。
//
// # 为什么是一个接口而不是直接用 UserClients
//
// 门禁只需要"查权限"这一个能力。给它整个 UserClients 会让中间件
// 有能力做任何用户操作 —— 而中间件是每个请求都经过的地方,
// 能力越小越好。⚠️ 这也让它在测试里容易替换。
type PermissionClient interface {
	// GetPermissions 查指定用户的权限集。
	//
	// ⭐ 空集是【正常返回】而不是错误 —— 普通注册用户就没有任何权限。
	// ⛔ 调用方不得把空集与"查询失败"混为一谈: 后者以 error 返回,
	// 而两者的正确处置相反 (空集 → 按无权限判定; 失败 → 拒绝并告警)。
	//
	// ⭐ active 顺路带回账号是否可用 —— 零额外查询, 让封禁在受限前缀上立即生效。
	GetPermissions(ctx context.Context, userID string) (perms []string, active bool, err error)
}

type permissionClient struct {
	users *UserClients
}

// NewPermissionClient 从 UserClients 收窄出一个只能查权限的客户端。
func NewPermissionClient(users *UserClients) PermissionClient {
	return &permissionClient{users: users}
}

func (c *permissionClient) GetPermissions(ctx context.Context, userID string) ([]string, bool, error) {
	resp, err := c.users.User.GetPermissions(ctx, connect.NewRequest(&userv1.GetPermissionsRequest{
		UserId: userID,
	}))
	if err != nil {
		return nil, false, fmt.Errorf("查询用户权限失败: %w", err)
	}
	perms := resp.Msg.GetPermissions()
	if perms == nil {
		perms = []string{}
	}
	return perms, resp.Msg.GetActive(), nil
}
