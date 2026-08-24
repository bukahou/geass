// Package client 是 gateway 唯一需要的下游客户端 (auth.Verify 验签)。
//
// 其他 4 个下游 (user/media/history/favorite) 走 httputil.ReverseProxy 透明转发,
// 不需要 Connect client。
package client

import (
	"context"
	"errors"
	"time"

	otelx "github.com/bukahou/geass-v3/pkg/otel"

	"connectrpc.com/connect"

	authv1 "github.com/bukahou/geass-v3/gen/auth/v1"
	"github.com/bukahou/geass-v3/gen/auth/v1/authv1connect"
)

// 业务错误。
var (
	// ErrTokenInvalid token 签名错或格式错。
	ErrTokenInvalid = errors.New("token 无效")
	// ErrTokenExpired token 已过期。
	ErrTokenExpired = errors.New("token 已过期")
)

// VerifyResult 是 Verify 成功后的 claims (用 map 解耦 proto)。
type VerifyResult struct {
	Claims map[string]any
}

// AuthClient 是 gateway middleware 调 auth.Verify 的 Facade。
type AuthClient interface {
	Verify(ctx context.Context, token string) (*VerifyResult, error)
}

type authClient struct {
	client authv1connect.AuthServiceClient
}

func NewAuthClient(baseURL string) AuthClient {
	// 5s 而非其余 client 的 10s: 验签在**每个**请求的关键路径上, 且 auth 是无 DB 的
	// 纯计算服务 (仅 HMAC 校验), 正常 RTT 在毫秒级 —— 超过 5s 基本等于 auth 已不可用,
	// 此时快速失败 (401) 好过让整条请求链路陪着等。
	httpClient := otelx.NewHTTPClient(5 * time.Second)
	return &authClient{
		client: authv1connect.NewAuthServiceClient(httpClient, baseURL),
	}
}

func (c *authClient) Verify(ctx context.Context, token string) (*VerifyResult, error) {
	req := connect.NewRequest(&authv1.VerifyRequest{Token: token})
	resp, err := c.client.Verify(ctx, req)
	if err != nil {
		// Connect 错误映射 (auth.Verify 失败统一是 CodeUnauthenticated)
		var connErr *connect.Error
		if errors.As(err, &connErr) && connErr.Code() == connect.CodeUnauthenticated {
			msg := connErr.Message()
			// auth 服务返 "token 已过期" 或 "token 无效", 通过 message 区分
			if msg != "" && (msg == "token 已过期" || containsExpired(msg)) {
				return nil, ErrTokenExpired
			}
			return nil, ErrTokenInvalid
		}
		return nil, err
	}

	return &VerifyResult{
		Claims: resp.Msg.GetClaims().AsMap(),
	}, nil
}

func containsExpired(s string) bool {
	for i := 0; i+len("过期") <= len(s); i++ {
		if s[i:i+len("过期")] == "过期" {
			return true
		}
	}
	return false
}
