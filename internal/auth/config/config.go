// Package config 是 auth 服务的运行时配置加载。
//
// 跟 media / history / favorite 不同, auth 配置无 DB DSN, 但多 JWT 相关项。
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// 监听地址, 含端口前缀 ":"
	GRPCPort string `env:"GEASS_AUTH_GRPC_PORT" envDefault:":9000"`

	// JWT 签名密钥 (生产必须从 K8s Secret 注入, 长度 >= 32 字节)。
	// 注: 开发默认值仅供本地, 切勿用于生产。
	JWTSecret string `env:"GEASS_JWT_SECRET" envDefault:"dev-only-unsafe-key-do-not-use-in-production"`

	// JWT issuer (iss claim), 默认 "geass-auth"。
	Issuer string `env:"GEASS_JWT_ISSUER" envDefault:"geass-auth"`

	// 默认 TTL (秒), Sign 请求 ttl_seconds=0 时使用。
	DefaultTTLSeconds int64 `env:"GEASS_AUTH_DEFAULT_TTL" envDefault:"3600"`

	// ServerKind 选择 HTTP server 实现 (跟 database/sql driver name 风格一致)。
	ServerKind string `env:"GEASS_AUTH_SERVER_KIND" envDefault:"nethttp"`
}

func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 auth 配置失败: %w", err)
	}
	return cfg, nil
}
