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
	"google.golang.org/protobuf/types/known/timestamppb"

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

// SignInput 要签的一张访问令牌。
type SignInput struct {
	Claims *authv1.AccessClaims
	// TTL 有效期, 必须大于 0, 从现在起算
	TTL time.Duration
	// IssuedAt 写进令牌的签发时刻; 零值 = 现在。只收现在前后 1 分钟以内的
	IssuedAt time.Time
}

// AuthClient 调 auth 服务的 Facade。
//
// v1 仅一个方法 Sign (user 不需要 Verify, 因为 gateway 帮 user 做了)。
type AuthClient interface {
	// Sign 调 auth.Sign 签发 JWT。Claims 缺必填项时不发请求、直接报错。
	Sign(ctx context.Context, in SignInput) (*SignResult, error)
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

func (c *authClient) Sign(ctx context.Context, in SignInput) (*SignResult, error) {
	if err := accessclaims.Validate(in.Claims); err != nil {
		return nil, err
	}

	msg := &authv1.SignRequest{AccessClaims: in.Claims, TtlSeconds: int64(in.TTL.Seconds())}
	if !in.IssuedAt.IsZero() {
		msg.IssuedAt = timestamppb.New(in.IssuedAt)
	}

	resp, err := c.client.Sign(ctx, connect.NewRequest(msg))
	if err != nil {
		return nil, fmt.Errorf("调 auth.Sign 失败: %w", err)
	}

	return &SignResult{
		Token:     resp.Msg.GetToken(),
		IssuedAt:  resp.Msg.GetIssuedAt().AsTime(),
		ExpiresAt: resp.Msg.GetExpiresAt().AsTime(),
	}, nil
}
