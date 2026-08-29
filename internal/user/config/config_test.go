package config

import (
	"testing"
)

// setRequiredEnv 提供 LoadConfig 的必填项。
//
// ⚠️ 为什么必须显式设: DBDSN 标了 `required` (凭证类配置无默认值, 见全局纪律)。
// 开发机的 shell 会自动加载 config 仓的 env 文件, 所以【本地不设也能过】——
// 而 CI 是干净环境, 不设就必然失败。测试若依赖环境变量, 就变成了
// "在我机器上是绿的"。本函数把依赖显式化, 让测试在任何机器上行为一致。
func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GEASS_USER_DB_DSN", "user:pass@tcp(127.0.0.1:3306)/testdb?parseTime=true")
}

// GEASS_USER_REDIS_SENTINEL_ADDRS 必须按逗号切成多个地址。
//
// 注: caarlos0/env 对切片本就默认逗号分隔, 故本测试锁的是【字段类型与 env 名不被改坏】,
// 而非 envSeparator 标签本身 —— 去掉那个标签行为不变(已实测)。
// 地址内容的清洗(空白/空项)由 verification.TestSanitizeAddrs 覆盖, 那里才是真正的
// 静默失败点。
func TestSentinelAddrsSplitByComma(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("GEASS_USER_REDIS_SENTINEL_ADDRS",
		"redis-sentinel-0.redis-sentinel.redis.svc:26379,"+
			"redis-sentinel-1.redis-sentinel.redis.svc:26379,"+
			"redis-sentinel-2.redis-sentinel.redis.svc:26379")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}

	if len(cfg.RedisSentinelAddrs) != 3 {
		t.Fatalf("应切成 3 个地址, 实际 %d 个: %#v —— 整串被当成单个地址时, "+
			"go-redis 不会报配置错误而是反复重试, 表现为注册随机失败",
			len(cfg.RedisSentinelAddrs), cfg.RedisSentinelAddrs)
	}
	for i, got := range cfg.RedisSentinelAddrs {
		want := "redis-sentinel-" + string(rune('0'+i)) + ".redis-sentinel.redis.svc:26379"
		if got != want {
			t.Errorf("第 %d 个地址: 期望 %q, 实际 %q", i, want, got)
		}
	}
}

// 未设置该变量时应为空切片, 且 NewRedisSentinelStore 会据此拒绝构造
// (见 verification.TestNewRedisSentinelStoreRejectsBadArgs)。
func TestSentinelAddrsEmptyWhenUnset(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("GEASS_USER_REDIS_SENTINEL_ADDRS", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if len(cfg.RedisSentinelAddrs) != 0 {
		t.Errorf("未配置时应为空, 实际 %#v", cfg.RedisSentinelAddrs)
	}
}

// VerificationStore 的默认值必须是 memory —— 本地开发不该被迫先起 Redis。
// 同时确认 redis-sentinel 相关项有可用默认值, 不会因为漏配而在本地炸掉。
func TestVerificationStoreDefaults(t *testing.T) {
	setRequiredEnv(t)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if cfg.VerificationStore != "memory" {
		t.Errorf("默认应为 memory (本地开发免依赖), 实际 %q", cfg.VerificationStore)
	}
	if cfg.RedisMasterName == "" {
		t.Error("RedisMasterName 应有默认值, 否则 Sentinel 模式漏配时错误信息不直观")
	}
}
