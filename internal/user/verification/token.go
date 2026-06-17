package verification

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
)

// TokenLength 是 token 字节长度 (32B = 256 bit, base64 后 ~43 字符)。
const TokenLength = 32

// CodeDigits 是邮箱验证码位数 (6 位数字, 暴力空间 100 万)。
const CodeDigits = 6

// GenerateCode 生成 6 位数字验证码 (crypto/rand, 保留前导零)。
//
// 用于注册邮箱验证: 区别于 GenerateToken 的 URL token, 验证码是人工输入的短码。
func GenerateCode() (string, error) {
	limit := big.NewInt(1_000_000) // [0, 999999]
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", fmt.Errorf("生成验证码失败: %w", err)
	}
	return fmt.Sprintf("%0*d", CodeDigits, n.Int64()), nil
}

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
