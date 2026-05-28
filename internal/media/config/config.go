// Package config 是 media 服务的运行时配置加载。
//
// 跟 pkg/config 区分: pkg/config 是 env 加载机制 (跨服务共享),
// 本包是 media 服务专属的 Config struct + 默认值。
//
// 加载方式: 用 caarlos0/env 库解析 struct tag, 环境变量优先, 缺失时用 envDefault。
// 生产部署时所有字段都应由 K8s ConfigMap / Secret 注入对应 env。
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

// Config 是 media 服务的运行时配置。
//
// struct tag 说明:
//   - env: 环境变量名
//   - envDefault: 缺失时的默认值 (本地开发友好)
//   - required: 缺失则 LoadConfig 报错 (生产强约束用)
type Config struct {
	// 监听地址, 含端口前缀 ":" (Connect server 同端口出 gRPC + HTTP/JSON)
	GRPCPort string `env:"GEASS_MEDIA_GRPC_PORT" envDefault:":9002"`

	// MySQL/TiDB DSN: "user:pwd@tcp(host:port)/db?charset=utf8mb4&parseTime=True&loc=Local"
	DBDSN string `env:"GEASS_MEDIA_DB_DSN" envDefault:"bukahou:bukahou123@tcp(localhost:3306)/geass_v2?charset=utf8mb4&parseTime=True&loc=Local"`

	// 静态资源 CDN base URL
	CDNBaseURL string `env:"GEASS_MEDIA_CDN_BASE_URL" envDefault:"https://s3-static.bukahou.com"`

	// ServerKind 选择 HTTP server 实现 (跟 database/sql driver name 风格一致)。
	// 候选值: "nethttp" (默认) / "echo" / "chi" / "gin"。
	// 切换 server 实现的方式: 改 env + 在 cmd/media/main.go 加对应实现的 _ import。
	ServerKind string `env:"GEASS_MEDIA_SERVER_KIND" envDefault:"nethttp"`
}

// LoadConfig 从环境变量解析 Config。
//
// 失败场景: required 字段缺失 / 字段类型不匹配 (如 int 字段传非数字)。
// 返回 error 让 main.go 在启动期立刻失败 (fail fast), 不要让无效配置进入运行时。
func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 media 配置失败: %w", err)
	}
	return cfg, nil
}
