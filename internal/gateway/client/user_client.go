// user_client.go 是 gateway BFF 调 user 服务的 Connect client。
//
// user 服务含 AuthService (登录/注册/刷新/登出) + UserService (profile/设置/会话)。
// 当前只接 AuthService 的公开端点; UserService (需登录态) 随鉴权中间件一起接。
package client

import (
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
