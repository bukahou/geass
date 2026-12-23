// Package client 封装 user 服务对外的跨服务调用 (目前仅 auth)。
//
// 用途: Login / Refresh 内部调 auth.Sign 拿 access_token (Mode B 标准流程)。
package client

import (
	"context"
	"fmt"
	"time"

	otelx "github.com/bukahou/geass/pkg/otel"

	"connectrpc.com/connect"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/gen/auth/v1/authv1connect"
	"github.com/bukahou/geass/pkg/accessclaims"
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
	// Sign 调 auth.Sign 签发 JWT。claims 缺必填项时不发请求、直接报错; ttl 必须大于 0。
	Sign(ctx context.Context, claims *authv1.AccessClaims, ttl time.Duration) (*SignResult, error)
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

func (c *authClient) Sign(ctx context.Context, claims *authv1.AccessClaims, ttl time.Duration) (*SignResult, error) {
	if err := accessclaims.Validate(claims); err != nil {
		return nil, err
	}

	req := connect.NewRequest(&authv1.SignRequest{
		AccessClaims: claims,
		// ⚠️ 旧格式必须同时带: 还没换新的 auth 只认它, 收到不带的请求会签出一张没有内容的令牌, 而且不报错
		Claims:     accessclaims.ToLegacy(claims),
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
