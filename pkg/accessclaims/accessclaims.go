// Package accessclaims 定义 access token 的内容 (契约 auth.v1.AccessClaims) 与 JWT 键名之间的对应,
// 以及签发前必须有哪几项。
//
// ⭐ 键名只在这里出现一次: 签发 (user → auth)、写进令牌 (auth)、读出来 (auth → gateway) 都经过本包。
// 键名是已经发出去的令牌的一部分, 改一个字符, 所有登录中的人就都要重新登录。
package accessclaims

import (
	"errors"

	"google.golang.org/protobuf/types/known/structpb"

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

// ============ 旧格式 (无类型的 Struct, 键名与 JWT 相同) ============
//
// auth / user / gateway 先后换新, 新旧副本会同时在跑, 所以写的一方两份都写、读的一方两份都认。
// 三个服务都不会再退回只认 Struct 的版本之后, 这一节与契约里标了 deprecated 的三个字段一起删。

// Pick 取有类型的那份; 对方是旧版、没有它时从旧格式里取。
func Pick(typed *authv1.AccessClaims, legacy *structpb.Struct) *authv1.AccessClaims {
	if typed != nil {
		return typed
	}
	return FromJWT(legacy.AsMap())
}

// ToLegacy 转成旧格式, 给还没换新的 auth 读。
func ToLegacy(c *authv1.AccessClaims) *structpb.Struct {
	fields := make(map[string]*structpb.Value, 3)
	for key, v := range ToJWT(c) {
		fields[key] = structpb.NewStringValue(v.(string))
	}
	return &structpb.Struct{Fields: fields}
}
