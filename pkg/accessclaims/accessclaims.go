// Package accessclaims 定义 access token 的内容 (契约 auth.v1.AccessClaims) 与 JWT 键名之间的对应,
// 以及签发前必须有哪几项。
//
// ⭐ 键名只在这里出现一次: 签发 (user → auth)、写进令牌 (auth)、读出来 (auth → gateway) 都经过本包。
// 键名是已经发出去的令牌的一部分, 改一个字符, 所有登录中的人就都要重新登录。
package accessclaims

import (
	"errors"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
)

const (
	keyUserID    = "userId"
	keyUsername  = "username"
	keySessionID = "sid" // 与 OIDC 的同名 claim 一个意思
)

// Validate 核对签发一张令牌必须有的内容。只看有没有值, 不查用户与会话是否存在。
func Validate(c *authv1.AccessClaims) error {
	if c.GetUserId() == "" {
		return errors.New("access token 的内容缺少用户 id")
	}
	if c.GetSessionId() == "" {
		return errors.New("access token 的内容缺少会话 id")
	}
	return nil
}

// ToJWT 转成写进 JWT 的键值。
func ToJWT(c *authv1.AccessClaims) map[string]any {
	return map[string]any{
		keyUserID:    c.GetUserId(),
		keyUsername:  c.GetUsername(),
		keySessionID: c.GetSessionId(),
	}
}

// FromJWT 从 JWT 的键值里取出内容。没有的、类型不是字符串的留空, 由调用方决定缺了怎么办。
func FromJWT(claims map[string]any) *authv1.AccessClaims {
	text := func(key string) string {
		s, _ := claims[key].(string)
		return s
	}
	return &authv1.AccessClaims{
		UserId:    text(keyUserID),
		Username:  text(keyUsername),
		SessionId: text(keySessionID),
	}
}
