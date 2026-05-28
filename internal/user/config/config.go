// Package config 是 user 服务的运行时配置加载。
//
// 配置项多于其他服务, 因为含:
//   - DB / 端口 (基础)
//   - AuthGRPCURL (调 auth.Sign)
//   - VerificationStore + RedisURL (验证码存储切换)
//   - Mailer + SMTP* + FrontendURL (邮件发送)
//   - Token TTL (access / refresh)
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// ========== 基础 ==========
	GRPCPort   string `env:"GEASS_USER_GRPC_PORT"   envDefault:":9001"`
	DBDSN      string `env:"GEASS_USER_DB_DSN"      envDefault:"bukahou:bukahou123@tcp(localhost:3306)/geass_v2?charset=utf8mb4&parseTime=True&loc=Local"`
	ServerKind string `env:"GEASS_USER_SERVER_KIND" envDefault:"nethttp"`

	// ========== auth 服务 (Mode B 必需) ==========
	AuthGRPCURL string `env:"GEASS_AUTH_GRPC_URL" envDefault:"http://localhost:9000"`

	// ========== Token TTL ==========
	// AccessTokenTTL: 短 token, 默认 1h
	// RefreshTokenTTL: 长 token, 默认 30d (2592000s)
	AccessTokenTTLSeconds  int64 `env:"GEASS_USER_ACCESS_TTL"  envDefault:"3600"`
	RefreshTokenTTLSeconds int64 `env:"GEASS_USER_REFRESH_TTL" envDefault:"2592000"`

	// ========== 验证码存储 ==========
	// VerificationStore: "memory" (默认, 单节点) / "redis" (生产)
	VerificationStore string `env:"GEASS_USER_VERIFICATION_STORE" envDefault:"memory"`
	// RedisURL: 仅 VerificationStore=redis 时用, 格式 "redis://:password@host:port/db"
	RedisURL string `env:"GEASS_USER_REDIS_URL" envDefault:"redis://localhost:6379/0"`
	// Redis Key 前缀 (避免跟其他服务的 key 冲突)
	RedisKeyPrefix string `env:"GEASS_USER_REDIS_PREFIX" envDefault:"geass:verify:"`

	// ========== 邮件 ==========
	// Mailer: "noop" (默认, console 输出) / "smtp" (真发邮件)
	Mailer string `env:"GEASS_USER_MAILER" envDefault:"noop"`

	// SMTP* 仅 Mailer=smtp 时必填
	SMTPHost     string `env:"GEASS_SMTP_HOST"     envDefault:"smtp.gmail.com"`
	SMTPPort     int    `env:"GEASS_SMTP_PORT"     envDefault:"587"`
	SMTPUsername string `env:"GEASS_SMTP_USERNAME"`
	SMTPPassword string `env:"GEASS_SMTP_PASSWORD"`
	SMTPFrom     string `env:"GEASS_SMTP_FROM"     envDefault:"Geass <noreply@bukahou.com>"`

	// FrontendURL: 邮件中链接的 base URL, e.g. "https://geass.bukahou.com"
	FrontendURL string `env:"GEASS_FRONTEND_URL" envDefault:"http://localhost:3000"`

	// ========== 邮件 Token TTL ==========
	VerifyEmailTTLSeconds   int64 `env:"GEASS_USER_VERIFY_EMAIL_TTL"   envDefault:"86400"` // 24h
	ResetPasswordTTLSeconds int64 `env:"GEASS_USER_RESET_PASSWORD_TTL" envDefault:"3600"`  // 1h
}

func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 user 配置失败: %w", err)
	}
	return cfg, nil
}
