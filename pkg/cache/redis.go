package cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// redisCache 是生产实现。两个构造函数分别对应单实例与 Sentinel,
// 共用同一个 *redis.Client (NewFailoverClient 返回的也是它)。
type redisCache struct {
	client *redis.Client
	// opTimeout 限制单次缓存操作耗时。缓存的价值是"比数据库快",
	// 若允许它慢过数据库, 缓存反而成了拖累 —— 超时即当未命中回源。
	opTimeout time.Duration
}

const defaultOpTimeout = 300 * time.Millisecond

// NewRedisCache 用 Redis URL 构造单实例缓存 (本地起 redis 容器时用)。
func NewRedisCache(redisURL string) (Cache, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("解析 Redis URL 失败: %w", err)
	}
	return newPingedCache(redis.NewClient(opt))
}

// NewRedisSentinelCache 用 Sentinel 构造高可用缓存 (生产)。
//
// masterName 须与 sentinel 配置里 `sentinel monitor <name>` 一致;
// sentinelAddrs 应给全部 sentinel —— 只给一个等于把它变成新的单点。
func NewRedisSentinelCache(masterName string, sentinelAddrs []string, db int) (Cache, error) {
	masterName = strings.TrimSpace(masterName)
	if masterName == "" {
		return nil, errors.New("Redis Sentinel 缺少 master name")
	}
	addrs := sanitizeAddrs(sentinelAddrs)
	if len(addrs) == 0 {
		return nil, errors.New("Redis Sentinel 缺少 sentinel 地址列表")
	}
	return newPingedCache(redis.NewFailoverClient(&redis.FailoverOptions{
		MasterName:    masterName,
		SentinelAddrs: addrs,
		DB:            db,
	}))
}

// sanitizeAddrs 去掉地址表里的空白与空项。
//
// 地址来自 ConfigMap 的逗号分隔串, env 库只按逗号切、不清洗。三种常见人为写法
// 都会产出【畸形但非空】的地址: "a, b"→" b" / "a,,c"→"" / "a,"→""。
// go-redis 不会把它们当配置错误, 而是拿着畸形地址反复重试。
func sanitizeAddrs(in []string) []string {
	out := make([]string, 0, len(in))
	for _, a := range in {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// newPingedCache 启动期 ping 一次早失败 —— 配错地址宁可启动即炸,
// 也好过"跑起来了但每次都未命中", 后者会安静地把缓存收益归零而无人察觉。
func newPingedCache(client *redis.Client) (Cache, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close() // 不 Close 会漏一个后台连接协程
		return nil, fmt.Errorf("Redis ping 失败: %w", err)
	}
	return &redisCache{client: client, opTimeout: defaultOpTimeout}, nil
}

func (c *redisCache) Get(ctx context.Context, key string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(ctx, c.opTimeout)
	defer cancel()

	val, err := c.client.Get(ctx, key).Bytes()
	switch {
	case err == nil:
		return val, true
	case errors.Is(err, redis.Nil):
		return nil, false // 正常未命中, 不记日志 (否则冷启动会刷屏)
	default:
		// 真实故障: 记一条 WARN 但绝不向上抛 —— 调用方回源即可, 业务不受影响
		slog.WarnContext(ctx, "缓存读取失败, 降级回源", "key", key, "err", err)
		return nil, false
	}
}

func (c *redisCache) Set(ctx context.Context, key string, val []byte, ttl time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, c.opTimeout)
	defer cancel()

	if err := c.client.Set(ctx, key, val, ttl).Err(); err != nil {
		slog.WarnContext(ctx, "缓存写入失败, 已忽略", "key", key, "err", err)
	}
}

// DeleteByPrefix 用 SCAN 分批删, 不用 KEYS。
//
// KEYS 会阻塞 Redis 单线程直到扫完全库 —— 在管理端点上调一次就可能让整个服务卡住。
// SCAN 是游标式的, 每次只扫一小批, 对线上无影响。
func (c *redisCache) DeleteByPrefix(ctx context.Context, prefix string) (int, error) {
	if strings.TrimSpace(prefix) == "" {
		// 空前缀会匹配全库。清缓存是低风险操作, 但"清光所有 key"不该由一个笔误触发。
		return 0, errors.New("拒绝按空前缀删除 (会匹配全部 key)")
	}

	var (
		cursor  uint64
		deleted int
	)
	for {
		keys, next, err := c.client.Scan(ctx, cursor, prefix+"*", 200).Result()
		if err != nil {
			return deleted, fmt.Errorf("SCAN 失败 (已删 %d): %w", deleted, err)
		}
		if len(keys) > 0 {
			n, err := c.client.Del(ctx, keys...).Result()
			if err != nil {
				return deleted, fmt.Errorf("DEL 失败 (已删 %d): %w", deleted, err)
			}
			deleted += int(n)
		}
		if next == 0 {
			return deleted, nil
		}
		cursor = next
	}
}

func (c *redisCache) Close() error { return c.client.Close() }
