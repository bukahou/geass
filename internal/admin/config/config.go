// Package config 是 admin 服务的运行时配置加载。
package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/bukahou/geass/pkg/cache"
)

type Config struct {
	// 监听地址, 含端口前缀 ":"
	GRPCPort string `env:"GEASS_ADMIN_GRPC_PORT" envDefault:":9006"`

	// 写的只有媒体表里可以改的资料与标签关联、画质标记 (media_issues)、操作记录 (admin_operations), 其余的表只读。
	// 这由代码保证, ⛔ 不要假设连库账号的权限会替代码兜底。
	DBDSN string `env:"GEASS_ADMIN_DB_DSN,required"`

	// 媒体 CDN 的地址, 用来把库里存的相对封面路径拼成完整地址。
	// 与 media 服务是同一个变量: 两个服务给出的封面地址必须一致。没有默认值, 缺了启动失败。
	MediaCDNBaseURL string `env:"GEASS_MEDIA_CDN_BASE_URL,required,notEmpty"`

	// ServerKind 选择 HTTP server 实现。
	ServerKind string `env:"GEASS_ADMIN_SERVER_KIND" envDefault:"nethttp"`

	// ---- media 缓存的 Redis (清缓存/看状态用) ----
	//
	// 刻意复用 GEASS_MEDIA_* 变量名而非另起 GEASS_ADMIN_*:
	// admin 管理的就是 media 的缓存, 两个名字指向同一个 Redis 才是事实;
	// 起两套名字 = 同一个值在 ConfigMap 里写两遍, 迟早漂移。
	Cache              string   `env:"GEASS_MEDIA_CACHE" envDefault:"noop"`
	RedisURL           string   `env:"GEASS_MEDIA_REDIS_URL" envDefault:"redis://localhost:6379/0"`
	RedisMasterName    string   `env:"GEASS_MEDIA_REDIS_MASTER_NAME" envDefault:"geass-redis"`
	RedisSentinelAddrs []string `env:"GEASS_MEDIA_REDIS_SENTINEL_ADDRS"`
	RedisDB            int      `env:"GEASS_MEDIA_REDIS_DB" envDefault:"0"`
	// CacheTTL media 的查询缓存存多久, 没设时与 media 服务同一个默认值 (cache.DefaultTTL)。
	CacheTTL time.Duration `env:"GEASS_MEDIA_CACHE_TTL"`
}

// LoadConfig 从环境变量解析 Config。
func LoadConfig() (Config, error) {
	cfg := Config{CacheTTL: cache.DefaultTTL}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 admin 配置失败: %w", err)
	}
	return cfg, nil
}
