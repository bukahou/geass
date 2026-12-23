package config

import (
	"testing"
	"time"

	"github.com/bukahou/geass/pkg/cache"
)

// 缓存时长: 没设用 cache.DefaultTTL (admin 服务据同一个值说明「多久以后才更新」), 设了用设的。
func TestLoadConfig_缓存时长(t *testing.T) {
	t.Setenv("GEASS_MEDIA_DB_DSN", "user:password@tcp(127.0.0.1:3306)/db")
	t.Setenv("GEASS_MEDIA_CDN_BASE_URL", "https://cdn.example.com")
	if cfg, err := LoadConfig(); err != nil || cfg.CacheTTL != cache.DefaultTTL {
		t.Errorf("没设时应为 %v, 实际 %v (%v)", cache.DefaultTTL, cfg.CacheTTL, err)
	}
	t.Setenv("GEASS_MEDIA_CACHE_TTL", "90m")
	if cfg, err := LoadConfig(); err != nil || cfg.CacheTTL != 90*time.Minute {
		t.Errorf("设了应为 90 分钟, 实际 %v (%v)", cfg.CacheTTL, err)
	}
}
