// Package config 是 favorite 服务的运行时配置加载。
// 跟 internal/history/config 同款机制 (caarlos0/env), 端口不同。
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// 监听地址, 含端口前缀 ":"
	GRPCPort string `env:"GEASS_FAVORITE_GRPC_PORT" envDefault:":9004"`

	// MySQL/TiDB DSN
	DBDSN string `env:"GEASS_FAVORITE_DB_DSN" envDefault:"bukahou:bukahou123@tcp(localhost:3306)/geass_v2?charset=utf8mb4&parseTime=True&loc=Local"`

	// media 服务 HTTP/2 地址 (用于 enrich 调 media)
	MediaGRPCURL string `env:"GEASS_MEDIA_GRPC_URL" envDefault:"http://localhost:9002"`

	// ServerKind 选择 HTTP server 实现 (跟 database/sql driver name 风格一致)。
	ServerKind string `env:"GEASS_FAVORITE_SERVER_KIND" envDefault:"nethttp"`
}

// LoadConfig 从环境变量解析 Config。
func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 favorite 配置失败: %w", err)
	}
	return cfg, nil
}
