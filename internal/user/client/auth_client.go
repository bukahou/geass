// Package client 封装 user 服务对外的跨服务调用 (目前仅 auth)。
//
// 用途: Login / Refresh 内部调 auth.Sign 拿 access_token (Mode B 标准流程)。
package client

import (
	"context"
	"fmt"
	"time"

	otelx "github.com/bukahou/geass-v3/pkg/otel"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/structpb"

	authv1 "github.com/bukahou/geass-v3/gen/auth/v1"
	"github.com/bukahou/geass-v3/gen/auth/v1/authv1connect"
)

// SignResult auth.Sign 的封装返回 (隐藏 proto 类型, service 层友好)。
type SignResult struct {
	Token     string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// AuthClient 调 auth 服务的 Facade。
//
// v1 仅一个方法 Sign (user 不需要 Verify, 因为 gateway 帮 user 做了)。
type AuthClient interface {
	// Sign 调 auth.Sign 签发 JWT。
	// claims: 业务 claims (如 userId/role), 不要含 iss/iat/exp (auth 自动注入)
	// ttl: 0 = auth 服务用默认 TTL (3600s)
	Sign(ctx context.Context, claims map[string]any, ttl time.Duration) (*SignResult, error)
}

type authClient struct {
	client authv1connect.AuthServiceClient
}

// NewAuthClient 构造 Connect client。baseURL 形如 "http://localhost:9000"。
func NewAuthClient(baseURL string) AuthClient {
	httpClient := otelx.NewHTTPClient(10 * time.Second)
	return &authClient{
		client: authv1connect.NewAuthServiceClient(httpClient, baseURL),
	}
}

func (c *authClient) Sign(ctx context.Context, claims map[string]any, ttl time.Duration) (*SignResult, error) {
	claimsStruct, err := structpb.NewStruct(claims)
	if err != nil {
		return nil, fmt.Errorf("序列化 claims 失败: %w", err)
	}

	req := connect.NewRequest(&authv1.SignRequest{
		Claims:     claimsStruct,
		TtlSeconds: int64(ttl.Seconds()),
	})

	resp, err := c.client.Sign(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 auth.Sign 失败: %w", err)
	}

	return &SignResult{
		Token:     resp.Msg.GetToken(),
		IssuedAt:  resp.Msg.GetIssuedAt().AsTime(),
		ExpiresAt: resp.Msg.GetExpiresAt().AsTime(),
	}, nil
}
