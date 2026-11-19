// Package client 是 gateway 调下游服务的 Connect 客户端 (auth 验签、user、media 各资源、
// history、favorite、library、admin) 与透传给下游的请求元数据。
package client

import (
	"context"
	"errors"
	"time"

	otelx "github.com/bukahou/geass/pkg/otel"

	"connectrpc.com/connect"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/gen/auth/v1/authv1connect"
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
	// 此时快速失败 (门禁回 503) 好过让整条请求链路陪着等。
	httpClient := otelx.NewHTTPClient(5 * time.Second)
	return &authClient{
		client: authv1connect.NewAuthServiceClient(httpClient, baseURL),
	}
}

func (c *authClient) Verify(ctx context.Context, token string) (*VerifyResult, error) {
	req := connect.NewRequest(&authv1.VerifyRequest{Token: token})
	resp, err := c.client.Verify(ctx, req)
	if err != nil {
		// auth.Verify 失败统一是 CodeUnauthenticated, 原因在结构化的 detail 里 (⛔ 不比较错误文案)
		var connErr *connect.Error
		if errors.As(err, &connErr) && connErr.Code() == connect.CodeUnauthenticated {
			if verifyFailureReason(connErr) == authv1.VerifyFailure_REASON_EXPIRED {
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

// verifyFailureReason 取 auth.Verify 错误上附带的结构化原因; 没有时返回 UNSPECIFIED (按无效处理)。
func verifyFailureReason(err *connect.Error) authv1.VerifyFailure_Reason {
	for _, d := range err.Details() {
		v, derr := d.Value()
		if derr != nil {
			continue
		}
		if f, ok := v.(*authv1.VerifyFailure); ok {
			return f.GetReason()
		}
	}
	return authv1.VerifyFailure_REASON_UNSPECIFIED
}
