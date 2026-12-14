package cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"

	geassotel "github.com/bukahou/geass/pkg/otel"
	"github.com/bukahou/geass/pkg/redistarget"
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

// ErrUnavailable 表示【连接不上 Redis】, 区别于【配置写错了】。
//
// 两者必须分开, 因为处置完全相反:
//   - 配置错误 (URL 解析失败 / master name 为空 / 地址列表为空): 部署事故, 永远不会自愈
//     → 启动即炸, 越早发现越好
//   - 连接失败 (Redis 挂了 / 网络不通): 外部依赖故障, 会恢复
//     → 绝不能把自己搭进去, 必须降级继续服务
//
// 早先的实现把两者混为一谈, 一律 os.Exit(1) —— 那意味着 Redis 挂掉会连带
// media 服务起不来、整站没有内容, 而缓存本该只是个可有可无的加速器。
var ErrUnavailable = errors.New("Redis 不可用")

// NewRedisCache 用 Redis URL 构造单实例缓存 (本地起 redis 容器时用)。
func NewRedisCache(redisURL string) (Cache, error) {
	return newRedisCacheFor(redistarget.Target{Kind: string(redistarget.KindRedis), URL: redisURL})
}

// NewRedisSentinelCache 用 Sentinel 构造高可用缓存 (生产)。
//
// masterName 须与 sentinel 配置里 `sentinel monitor <name>` 一致;
// sentinelAddrs 应给全部 sentinel —— 只给一个等于把它变成新的单点。
func NewRedisSentinelCache(masterName string, sentinelAddrs []string, db int) (Cache, error) {
	return newRedisCacheFor(redistarget.Target{
		Kind: string(redistarget.KindSentinel), MasterName: masterName, SentinelAddrs: sentinelAddrs, DB: db,
	})
}

// OpenOptional 按目标装配可选缓存, 是全项目缓存的唯一装配入口。
//
//	没配置        → noop, enabled=false
//	配置写错      → error, 调用方拒绝启动 (这不会自愈)
//	配了但连不上  → 照常返回 Redis 实现与 enabled=true, 记一条 WARN;
//	                go-redis 在后台重连, 连上前每次读写都按未命中处理, Redis 恢复后自动生效
//
// enabled 供调用方区分「没配缓存」与「配了但此刻不可用」(后者由每次操作的结果体现)。
func OpenOptional(t redistarget.Target, purpose string) (c Cache, enabled bool, err error) {
	if !t.Enabled() {
		return NewNoopCache(), false, nil
	}
	c, err = newRedisCacheFor(t)
	if errors.Is(err, ErrUnavailable) {
		slog.Warn("Redis 暂时连不上, 带自动重连继续运行; 连上前按没有缓存处理",
			"purpose", purpose, "kind", t.Kind, "err", err)
		return c, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	return c, true, nil
}

// newRedisCacheFor 先校验配置 (错了返回非 ErrUnavailable 的错误), 再建客户端并 ping 一次。
//
// GEASS_OTEL_INSTRUMENT 含 redis 时, 每条命令一段 client span (见 instrumentRedisTracing)。
func newRedisCacheFor(t redistarget.Target) (Cache, error) {
	var tp trace.TracerProvider
	if geassotel.InstrumentationEnabled(geassotel.InstrumentRedis) {
		tp = otel.GetTracerProvider()
	}
	return newRedisCacheWith(t, tp)
}

// newRedisCacheWith 同 newRedisCacheFor; tp 非 nil 时接上命令段 (测试直接传内存导出器)。
func newRedisCacheWith(t redistarget.Target, tp trace.TracerProvider) (Cache, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	var client *redis.Client
	if t.IsSentinel() {
		client = redis.NewFailoverClient(&redis.FailoverOptions{
			MasterName:    t.Master(),
			SentinelAddrs: t.Addrs(),
			DB:            t.DB,
		})
	} else {
		opt, err := redis.ParseURL(t.URL)
		if err != nil {
			return nil, fmt.Errorf("解析 Redis URL 失败: %w", err)
		}
		client = redis.NewClient(opt)
	}
	c, err := newPingedCache(client)
	// 埋点接在启动 ping 之后: ping 不在任何请求里, 记下来只是一条孤立的链路。
	// 连不上 (ErrUnavailable) 时照样接 —— client 会在后台重连, 连上后的命令要有段。
	if tp != nil {
		if ierr := instrumentRedisTracing(client, tp); ierr != nil {
			_ = client.Close()
			return nil, ierr
		}
	}
	return c, err
}

// instrumentRedisTracing 接上 go-redis 官方的 OpenTelemetry hook。
//
//   - WithDBStatement(false): ⚠️ 默认把整条命令连同参数写进段 —— 缓存的 SET 会把整个缓存值写进去
//   - WithCallerEnabled(false): 默认记调用方位置, 但命令都经本包封装, 永远指向本文件, 没有信息量,
//     还要每条命令走一次 runtime.Callers
//
// 段名是命令名 (get / set / scan …), 不含 key 与值。
func instrumentRedisTracing(client *redis.Client, tp trace.TracerProvider) error {
	if err := redisotel.InstrumentTracing(client,
		redisotel.WithTracerProvider(tp),
		redisotel.WithDBStatement(false),
		redisotel.WithCallerEnabled(false),
	); err != nil {
		return fmt.Errorf("装配 Redis 链路埋点失败: %w", err)
	}
	return nil
}

// newPingedCache 启动期 ping 一次, 只为区分「连上了」与「暂时连不上」并让调用方留痕。
func newPingedCache(client *redis.Client) (Cache, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c := &redisCache{client: client, opTimeout: defaultOpTimeout}

	if err := client.Ping(ctx).Err(); err != nil {
		// ⚠️ 【故意】连同 client 一起返回, 而不是 Close 掉换 noop。
		//
		// 理由: 运行期路径本来就对故障免疫 (Get 出错即当未命中回源), 所以一个连不上的
		// client 在功能上等价于 noop —— 但它多了一样 noop 没有的东西: go-redis 会在
		// 后台自动重连。Redis 恢复后缓存【自动生效】, 不需要重启 Pod。
		//
		// 若这里换成 noop, 就永久失去了缓存, 直到有人注意到并重启服务。
		return c, fmt.Errorf("%w: ping 失败: %v", ErrUnavailable, err)
	}
	return c, nil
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

func (c *redisCache) Incr(ctx context.Context, key string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, c.opTimeout)
	defer cancel()
	return c.client.Incr(ctx, key).Result()
}

func (c *redisCache) Close() error { return c.client.Close() }
