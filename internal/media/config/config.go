// Package config 是 media 服务的运行时配置加载。
//
// 加载方式: 用 caarlos0/env 库解析 struct tag, 环境变量优先, 缺失时用 envDefault。
// 生产部署时所有字段都应由 K8s ConfigMap / Secret 注入对应 env。
package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/bukahou/geass/pkg/cache"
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
	DBDSN string `env:"GEASS_MEDIA_DB_DSN,required"`

	// 静态资源 CDN base URL
	CDNBaseURL string `env:"GEASS_MEDIA_CDN_BASE_URL" envDefault:"https://s3-static.bukahou.com"`

	// ServerKind 选择 HTTP server 实现 (跟 database/sql driver name 风格一致)。
	// 候选值: "nethttp" (默认) / "echo" / "chi" / "gin"。
	// 切换 server 实现的方式: 改 env + 在 cmd/media/main.go 加对应实现的 _ import。
	ServerKind string `env:"GEASS_MEDIA_SERVER_KIND" envDefault:"nethttp"`

	// ========== 查询缓存 (第 1 档: 筛选器选项) ==========
	// Cache 选实现:
	//   "noop"           无缓存 (默认) —— 本地开发免起 Redis, 与生产走同一条代码路径
	//   "redis"          单实例 Redis
	//   "redis-sentinel" Sentinel 高可用 —— 生产
	Cache string `env:"GEASS_MEDIA_CACHE" envDefault:"noop"`
	// CacheTTL: 缓存条目存活时长。
	// ⚠️ 这是【兜底】而非保鲜手段 —— 入库脚本直连 TiDB 写库、不经过本服务,
	// 所以没有主动失效通路; 新内容即时可见靠管理端点手动刷新 (在后台改资料时由 admin 服务顺手清)。正因如此 TTL 可以设长,
	// 把绝大多数请求挡在 TiDB 之外。
	// 没设时用 cache.DefaultTTL。
	CacheTTL time.Duration `env:"GEASS_MEDIA_CACHE_TTL"`

	// 仅 Cache=redis 时用
	RedisURL string `env:"GEASS_MEDIA_REDIS_URL" envDefault:"redis://localhost:6379/0"`
	// 仅 Cache=redis-sentinel 时用
	RedisMasterName string `env:"GEASS_MEDIA_REDIS_MASTER_NAME" envDefault:"geass-redis"`
	// 要给全部 sentinel —— 只给一个就把它变成了新的单点
	RedisSentinelAddrs []string `env:"GEASS_MEDIA_REDIS_SENTINEL_ADDRS" envSeparator:","`
	RedisDB            int      `env:"GEASS_MEDIA_REDIS_DB" envDefault:"0"`
}

// LoadConfig 从环境变量解析 Config。
//
// 失败场景: required 字段缺失 / 字段类型不匹配 (如 int 字段传非数字)。
// 返回 error 让 main.go 在启动期立刻失败 (fail fast), 不要让无效配置进入运行时。
func LoadConfig() (Config, error) {
	cfg := Config{CacheTTL: cache.DefaultTTL}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 media 配置失败: %w", err)
	}
	return cfg, nil
}
