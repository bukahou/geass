// Package password 封装密码哈希工具 (仅 BCrypt, 不兼容旧 SHA-256)。
//
// 跟 Java 旧版 PasswordUtil 的差异:
//   - 不做 SHA-256 兼容 (假设生产 DB 密码都已升级到 BCrypt)
//   - 不做 needsRehash 自动升级逻辑 (无 SHA-256 来源)
package password

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

// DefaultCost 是 BCrypt 工作因子 (10 = ~80ms 计算时间)。
const DefaultCost = bcrypt.DefaultCost

// 业务错误。
var (
	// ErrMismatch 密码不匹配 (api 层映射为 connect.CodeInvalidArgument 或 Unauthenticated)。
	ErrMismatch = errors.New("密码错误")
	// ErrTooShort 密码长度不足。
	ErrTooShort = errors.New("密码长度不足 (至少 6 个字符)")
)

// MinLength 最小密码长度 (跟 Java RegisterRequest 一致)。
const MinLength = 6

// Hash BCrypt 哈希明文密码。
func Hash(plain string) (string, error) {
	if len(plain) < MinLength {
		return "", ErrTooShort
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

// Verify 验证明文密码是否匹配 BCrypt 哈希。
// 返回 ErrMismatch 表示密码错误 (不是 internal error)。
func Verify(plain, hashed string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hashed), []byte(plain))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return ErrMismatch
	}
	return err
}
