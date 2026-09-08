// Package config 是 diary 服务的运行时配置加载。
// 与 internal/favorite/config 同款机制 (caarlos0/env), 端口不同。
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// 监听地址, 含端口前缀 ":"
	//
	// ⚠️ 9006 —— gateway 的 gRPC 占了 9005, 所以从 9006 起。
	GRPCPort string `env:"GEASS_DIARY_GRPC_PORT" envDefault:":9006"`

	// MySQL/TiDB DSN。⛔ 无默认值 + required: 忘配时启动即炸,
	// 优于"默默连了个错库"(全局 CLAUDE.md 凭证纪律)。
	DBDSN string `env:"GEASS_DIARY_DB_DSN,required"`

	// media 服务地址 (enrich 关联作品用)
	MediaGRPCURL string `env:"GEASS_MEDIA_GRPC_URL" envDefault:"http://localhost:9002"`

	// ServerKind 选择 HTTP server 实现
	ServerKind string `env:"GEASS_DIARY_SERVER_KIND" envDefault:"nethttp"`
}

// LoadConfig 从环境变量解析 Config。
func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 diary 配置失败: %w", err)
	}
	return cfg, nil
}
