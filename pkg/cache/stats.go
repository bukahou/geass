package cache

import (
	"context"
	"strconv"
	"strings"
)

// CacheStats 是缓存实例的运行统计。
type CacheStats struct {
	// KeyCount 是指定前缀下的 key 数。
	KeyCount int64
	// Hits / Misses 来自 Redis INFO stats, 是【实例级】计数 (含非本前缀的 key)。
	// 当前 Redis 只服务 media 缓存与验证码, 所以数值仍有参考意义; 若将来共享给
	// 更多用途, 这两个字段的解读要跟着变。
	Hits   int64
	Misses int64
}

// StatsProvider 是 Cache 的【可选】能力接口。
//
// 不并进 Cache 接口本体: 那会强迫 noop 与所有测试 fake 实现一个只有 redis
// 才有意义的方法。调用方类型断言, 断言失败 = 该实现不支持统计 (如 noop)。
type StatsProvider interface {
	Stats(ctx context.Context, prefix string) (CacheStats, error)
}

// Stats 实现 StatsProvider: SCAN 数 key + INFO stats 取命中计数。
//
// SCAN 而非 KEYS: 与 DeleteByPrefix 同理, KEYS 在大 keyspace 上会阻塞 Redis。
func (c *redisCache) Stats(ctx context.Context, prefix string) (CacheStats, error) {
	var out CacheStats

	iter := c.client.Scan(ctx, 0, prefix+"*", 200).Iterator()
	for iter.Next(ctx) {
		out.KeyCount++
	}
	if err := iter.Err(); err != nil {
		return out, err
	}

	info, err := c.client.Info(ctx, "stats").Result()
	if err != nil {
		return out, err
	}
	out.Hits = parseInfoInt(info, "keyspace_hits")
	out.Misses = parseInfoInt(info, "keyspace_misses")
	return out, nil
}

// parseInfoInt 从 INFO 输出里取一个整数字段; 取不到返回 0 (统计缺失不该让整个状态页报错)。
func parseInfoInt(info, field string) int64 {
	for _, line := range strings.Split(info, "\r\n") {
		if v, ok := strings.CutPrefix(line, field+":"); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return n
		}
	}
	return 0
}

var _ StatsProvider = (*redisCache)(nil)
