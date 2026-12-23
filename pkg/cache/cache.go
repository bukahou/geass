// Package cache 是查询缓存的横切设施: 对外一个 Facade (New) + 一份契约 (Cache),
// 底下两个实现 (redis / noop)。
//
// # 三条不可动摇的设计约束
//
// ① 缓存故障绝不能变成业务故障。
// Get 不返回 error —— 未命中与出错在调用方看来是同一件事: 去数据库拿。
// Redis 挂了, 服务应该退化成"每次都查库"而不是 500。
//
// ② 未命中不是错误。
// 用 (值, 命中 bool) 而非 (值, error), 免得调用方被迫写 errors.Is 判断
// "这个 error 是真错还是只是没命中"。
//
// ③ 本地开发不该被迫起 Redis。
// 默认 noop 实现: 永远未命中、写入丢弃, 行为等价于"没有缓存", 与生产逻辑同一条代码路径。
package cache

import (
	"context"
	"time"
)

// DefaultTTL 媒体查询缓存默认存多久 (GEASS_MEDIA_CACHE_TTL 没设时)。写缓存的 media 与说明「多久以后才更新」的 admin 共用。
const DefaultTTL = 12 * time.Hour

// Cache 是缓存读写契约。实现必须满足: 任何内部错误都自行吞掉并降级, 不向上抛。
type Cache interface {
	// Get 取值。未命中或出错均返回 hit=false —— 调用方一律回源。
	Get(ctx context.Context, key string) (val []byte, hit bool)

	// Set 写入。失败静默忽略 (缓存写不进去不该让请求失败)。
	Set(ctx context.Context, key string, val []byte, ttl time.Duration)

	// DeleteByPrefix 按前缀批量删, 用于手动刷新。返回删除条数。
	// 这是唯一允许返回 error 的方法 —— 它由管理端点显式调用, 调用方需要知道结果。
	DeleteByPrefix(ctx context.Context, prefix string) (int, error)

	// Incr 把计数器加一并返回新值 (key 不存在时从 0 起算, 不设过期)。用于失效用的代次号。
	// 与 DeleteByPrefix 一样返回 error —— 调用方靠它保证正确性, 需要知道它没成功。
	Incr(ctx context.Context, key string) (int64, error)

	// Close 释放连接。
	Close() error
}
