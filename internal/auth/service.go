// Package auth 是 JWT Token Factory 服务的业务层。
//
// 跟其他服务的核心差异:
//   - 无 DB / 无 client / 无下游调用 (纯 JWT 工厂)
//   - 业务层 = JWT codec 的薄包装
//   - 持有的状态: 一个 Codec 实例 (内含 secret + issuer + defaultTTL)
package auth

import (
	"context"
	"time"

	"github.com/bukahou/geass-go/internal/auth/jwt"
)

// SignResult Sign 业务层返回结构。
type SignResult struct {
	Token     string
	IssuedAt  time.Time
	ExpiresAt time.Time
	Claims    map[string]any
}

// VerifyResult Verify 业务层返回结构。
type VerifyResult struct {
	Claims    map[string]any
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// Service 是 auth 资源的业务层接口。
//
// 没有内部存储, 所有方法纯函数 (输入相同 → 输出相同, 受 time.Now() 影响除外)。
type Service interface {
	// Sign 签发 token。
	// ttl <= 0 时用 Codec 的 defaultTTL。
	Sign(ctx context.Context, claims map[string]any, ttl time.Duration) (*SignResult, error)

	// Verify 验证 token。
	// 失败 (签名错 / 过期) 通过 jwt.Err* sentinel 错误透出, api 层映射 connect.Code。
	Verify(ctx context.Context, token string) (*VerifyResult, error)
}

type service struct {
	codec *jwt.Codec
}

// NewService 工厂构造。
func NewService(codec *jwt.Codec) Service {
	return &service{codec: codec}
}

func (s *service) Sign(ctx context.Context, claims map[string]any, ttl time.Duration) (*SignResult, error) {
	issued, err := s.codec.Encode(claims, ttl)
	if err != nil {
		return nil, err
	}

	result := &SignResult{
		Token:     issued.Token,
		IssuedAt:  issued.IssuedAt,
		ExpiresAt: issued.ExpiresAt,
		Claims:    issued.Claims,
	}
	return result, nil
}

func (s *service) Verify(ctx context.Context, token string) (*VerifyResult, error) {
	decoded, err := s.codec.Decode(token)
	if err != nil {
		return nil, err
	}

	result := &VerifyResult{
		Claims:    decoded.Claims,
		IssuedAt:  decoded.IssuedAt,
		ExpiresAt: decoded.ExpiresAt,
	}
	return result, nil
}
