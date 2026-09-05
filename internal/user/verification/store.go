// Package verification 提供"短期验证码 token"的存储抽象。
//
// 用于 2 个场景:
//   - 邮箱验证: SendVerifyEmail 生成 token → 邮件发送 → VerifyEmail 消费
//   - 密码重置: ForgotPassword 生成 token → 邮件发送 → ResetPassword 消费
//
// 抽象目标 (Facade + 多实现):
//   - 开发期: MemoryStore (零依赖)
//   - 生产期: RedisStore (跨实例共享, 持久化)
//   - 配置切换: cmd/user/main.go 按 env 选实现
package verification

import (
	"context"
	"errors"
	"github.com/bukahou/geass-v3/pkg/binuuid"
	"time"
)

// Purpose 区分 token 用途, 避免邮箱验证 token 被误用为密码重置。
type Purpose string

const (
	PurposeVerifyEmail   Purpose = "verify_email"
	PurposeResetPassword Purpose = "reset_password"
	PurposeRegister      Purpose = "register" // 注册邮箱验证码 (用户还不存在, key=email)
)

// Data 是 token 关联的业务数据 (内存 / Redis 都按此 schema 序列化)。
type Data struct {
	UserID   binuuid.ID `json:"user_id"` // 注册场景为零值 (用户还没建)
	Email    string     `json:"email"`
	Code     string     `json:"code,omitempty"` // 注册验证码 (PurposeRegister 用; token 场景留空, key 即凭证)
	Purpose  Purpose    `json:"purpose"`
	IssuedAt time.Time  `json:"issued_at"`
}

// ErrNotFound token 不存在或已过期。
var ErrNotFound = errors.New("verification token 不存在或已过期")

// Store 是 token 存储 Facade。
//
// 实现要求:
//   - Set: 写入 + 设置 TTL
//   - Get: 读取 (过期返 ErrNotFound)
//   - Delete: 一次性消费后立即删除 (防重放)
type Store interface {
	Set(ctx context.Context, token string, data Data, ttl time.Duration) error
	Get(ctx context.Context, token string) (*Data, error)
	Delete(ctx context.Context, token string) error
}
