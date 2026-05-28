package verification

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
)

// TokenLength 是 token 字节长度 (32B = 256 bit, base64 后 ~43 字符)。
const TokenLength = 32

// GenerateToken 生成 URL-safe 随机 token。
//
// 使用 crypto/rand (密码学安全), base64 url-safe 编码 (无 padding):
//
//	abc-DEF_123... (43 字符, 适合 URL query / form data)
func GenerateToken() (string, error) {
	buf := make([]byte, TokenLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成随机 token 失败: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
