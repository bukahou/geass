// Package config 是 history 服务的运行时配置加载。
//
// 跟 internal/media/config 同款机制 (caarlos0/env), 但字段不同:
//   - 加 MediaGRPCURL: history 需要调 media 服务做 enrich
//   - 不需要 CDNBaseURL: history 自己不拼 URL, 由 media 服务负责
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

// Config 是 history 服务的运行时配置。
type Config struct {
	// 监听地址, 含端口前缀 ":"
	GRPCPort string `env:"GEASS_HISTORY_GRPC_PORT" envDefault:":9003"`

	// MySQL/TiDB DSN
	DBDSN string `env:"GEASS_HISTORY_DB_DSN" envDefault:"bukahou:bukahou123@tcp(localhost:3306)/geass_v2?charset=utf8mb4&parseTime=True&loc=Local"`

	// media 服务 HTTP/2 地址 (用于 enrich 调 media)
	//   本地: http://localhost:9002
	//   K8s: http://media:9002 (通过 Service DNS)
	MediaGRPCURL string `env:"GEASS_MEDIA_GRPC_URL" envDefault:"http://localhost:9002"`

	// ServerKind 选择 HTTP server 实现 (跟 database/sql driver name 风格一致)。
	// 候选值: "nethttp" (默认) / "echo" / "chi" / "gin"。
	ServerKind string `env:"GEASS_HISTORY_SERVER_KIND" envDefault:"nethttp"`
}

// LoadConfig 从环境变量解析 Config。
//
// 失败场景: required 字段缺失 / 字段类型不匹配。
// 返回 error 让 main.go 在启动期立刻失败 (fail fast)。
func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 history 配置失败: %w", err)
	}
	return cfg, nil
}
