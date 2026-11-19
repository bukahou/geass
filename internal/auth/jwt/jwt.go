// Package jwt 封装 JWT 编解码工具 (HS256 + 对称密钥)。
//
// 设计:
//   - 单一职责: 把"map[string]any claims" 跟"JWT 字符串"互转
//   - 不持有业务概念 (不知道 userId / role 是什么, 只是 key-value)
//   - 标准 claims (iss / iat / exp) 由本包负责注入, caller 不用关心
//
// 库选型: github.com/golang-jwt/jwt/v5
//   - Go 社区主流 JWT 库 (类似 Java Nimbus)
//   - 简单稳定, 被 Auth0 / Hashicorp / Caddy 等用
package jwt

import (
	"errors"
	"fmt"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"
)

// Codec 是 JWT 编解码工厂, 持有签发参数。
//
// 一个 Codec 实例对应一组 (secret, issuer, defaultTTL):
//   - 密钥泄漏时只换 Codec 实例即可
//   - 测试时可 mock 不同 issuer 的 Codec
type Codec struct {
	secret     []byte
	issuer     string
	defaultTTL time.Duration
}

// NewCodec 构造 Codec。
//
// secret 至少 minSecretLen 字节 (HS256 的密钥不该短于摘要长度; 配置库的 required 只判断变量存在)。
// issuer 通常是服务名 "geass-auth"。
// defaultTTL <= 0 时取兜底值 1h。
func NewCodec(secret, issuer string, defaultTTL time.Duration) (*Codec, error) {
	if len(secret) < minSecretLen {
		return nil, fmt.Errorf("JWT secret 至少 %d 字节", minSecretLen)
	}
	if issuer == "" {
		issuer = "geass-auth"
	}
	if defaultTTL <= 0 {
		defaultTTL = time.Hour
	}
	return &Codec{
		secret:     []byte(secret),
		issuer:     issuer,
		defaultTTL: defaultTTL,
	}, nil
}

// minSecretLen 是 HMAC-SHA256 密钥的下限 (与摘要等长)。
const minSecretLen = 32

// Issued 是 Encode 返回的元信息 (token + 时间戳)。
type Issued struct {
	Token     string
	IssuedAt  time.Time
	ExpiresAt time.Time
	Claims    map[string]any // 最终签发的完整 claims (含 iss/iat/exp)
}

// Encode 把 claims 签发为 JWT。
//
// 行为:
//   - 删除 caller 传入的 iss / iat / exp / nbf (保留 claims 由本包接管)
//   - 自动注入 iss = c.issuer / iat = now / exp = now + ttl
//   - ttl <= 0 时用 defaultTTL
//
// 返回的 Issued.Claims 含完整签发后的 claim set (调用方可直接返回给前端)。
func (c *Codec) Encode(claims map[string]any, ttl time.Duration) (*Issued, error) {
	if ttl <= 0 {
		ttl = c.defaultTTL
	}

	now := time.Now()
	expiresAt := now.Add(ttl)

	// 合并 caller claims + 标准 claims (标准 claim 优先级最高)
	merged := make(map[string]any, len(claims)+4)
	for k, v := range claims {
		// 跳过 caller 试图覆盖的保留 claim
		if k == "iss" || k == "iat" || k == "exp" || k == "nbf" {
			continue
		}
		merged[k] = v
	}
	merged["iss"] = c.issuer
	merged["iat"] = now.Unix()
	merged["exp"] = expiresAt.Unix()

	tok := gojwt.NewWithClaims(gojwt.SigningMethodHS256, gojwt.MapClaims(merged))
	signed, err := tok.SignedString(c.secret)
	if err != nil {
		return nil, fmt.Errorf("签发 JWT 失败: %w", err)
	}

	return &Issued{
		Token:     signed,
		IssuedAt:  now,
		ExpiresAt: expiresAt,
		Claims:    merged,
	}, nil
}

// Decoded 是 Decode 返回的元信息。
type Decoded struct {
	Claims    map[string]any
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// 业务错误 (api 层映射到 connect.CodeUnauthenticated)。
var (
	// ErrInvalidToken token 格式错 / 签名错 / 签名算法不匹配。
	ErrInvalidToken = errors.New("token 无效")
	// ErrExpiredToken token 格式签名都对, 但已过期。
	ErrExpiredToken = errors.New("token 已过期")
)

// Decode 验证 token 签名并返 claims。
//
// 错误区分:
//   - 签名错 / 格式错 → ErrInvalidToken
//   - 过期 → ErrExpiredToken (跟 Invalid 区分, 供 api 层精细化错误信息)
//
// 过期 token 也不返 claims (Mode B 下 refresh 用 user_sessions 不靠过期 token)。
func (c *Codec) Decode(token string) (*Decoded, error) {
	// 只接受本 Codec 签发的形态: HS256 (挡 alg=none 与其它 HMAC 变体)、签发者是自己、必须有过期时间。
	// Encode 签出的令牌总是带 iss 与 exp, 所以这三条不影响存量令牌。
	parsed, err := gojwt.Parse(token, func(t *gojwt.Token) (any, error) {
		return c.secret, nil
	},
		gojwt.WithValidMethods([]string{gojwt.SigningMethodHS256.Alg()}),
		gojwt.WithIssuer(c.issuer),
		gojwt.WithExpirationRequired(),
	)

	// 过期 token 的 err 是 ErrTokenExpired, parsed 仍非 nil 但 .Valid = false
	if err != nil {
		if errors.Is(err, gojwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}
	if !parsed.Valid {
		return nil, ErrInvalidToken
	}

	mc, ok := parsed.Claims.(gojwt.MapClaims)
	if !ok {
		return nil, ErrInvalidToken
	}

	issuedAt, expiresAt := extractTimes(mc)

	return &Decoded{
		Claims:    map[string]any(mc),
		IssuedAt:  issuedAt,
		ExpiresAt: expiresAt,
	}, nil
}

// extractTimes 从 claims 里读 iat / exp (JWT 标准 unix 秒)。
// 缺失或类型错时返零值, 由 caller 判断要不要报错。
func extractTimes(c gojwt.MapClaims) (issuedAt, expiresAt time.Time) {
	if v, ok := c["iat"]; ok {
		issuedAt = toTime(v)
	}
	if v, ok := c["exp"]; ok {
		expiresAt = toTime(v)
	}
	return
}

func toTime(v any) time.Time {
	switch n := v.(type) {
	case float64:
		return time.Unix(int64(n), 0)
	case int64:
		return time.Unix(n, 0)
	case int:
		return time.Unix(int64(n), 0)
	default:
		return time.Time{}
	}
}
