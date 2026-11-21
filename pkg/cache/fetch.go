package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"golang.org/x/sync/singleflight"
)

// loads 合并同一个 key 的并发回源: 热点 key 过期的那一瞬间, 几十个并发请求同时未命中,
// 不合并就是几十条一模一样的数据库查询。
var loads singleflight.Group

// Fetch 是缓存的对外主入口 (Facade): 先查缓存, 未命中则回源并写回。
//
// 调用方只需写一行:
//
//	return cache.Fetch(ctx, c, key, ttl, func() ([]int64, error) { return repo.ListUsedTagIDs(ctx) })
//
// 而不必自己处理序列化、未命中分支、写回、以及"缓存坏了怎么办"。
//
// # 语义保证
//
//   - 回源失败 → 原样返回该 error, 不写缓存 (绝不缓存失败结果, 否则一次抖动会被固化 TTL 之久)
//   - 缓存里的值反序列化失败 → 当作未命中回源 (数据结构变更后残留的旧格式不该让服务报错)
//   - 缓存读写故障 → 已在 Cache 实现内部吞掉, 这里只会看到"未命中"
//   - 同一个 key 的并发未命中只回源一次, 其余请求共用结果; 共用到的那次若因发起它的请求被取消而失败,
//     本请求 (自己的 ctx 还在) 再单独回源一次, ⛔ 不让别人的断开连累自己
//
// 泛型参数 T 必须能被 encoding/json 往返 —— 目前用武之地都是 []int64 / []string
// 这类朴素切片, 满足。
func Fetch[T any](
	ctx context.Context,
	c Cache,
	key string,
	ttl time.Duration,
	load func() (T, error),
) (T, error) {
	var zero T

	if raw, hit := c.Get(ctx, key); hit {
		var cached T
		if err := json.Unmarshal(raw, &cached); err == nil {
			return cached, nil
		}
		// 反序列化失败 = 缓存里是旧格式或脏数据。记一条 WARN 后当未命中处理,
		// 回源的新值会顺带把它覆盖掉, 无需人工清理。
		slog.WarnContext(ctx, "缓存值反序列化失败, 按未命中回源", "key", key)
	}

	loadAndStore := func() (any, error) {
		val, err := load()
		if err != nil {
			return zero, err
		}
		if raw, err := json.Marshal(val); err == nil {
			c.Set(ctx, key, raw, ttl)
		} else {
			// 序列化不了说明类型本身有问题, 值得记 —— 但不影响本次请求
			slog.WarnContext(ctx, "缓存值序列化失败, 本次不写缓存", "key", key, "err", err)
		}
		return val, nil
	}

	v, err, shared := loads.Do(key, loadAndStore)
	if err != nil && shared && ctx.Err() == nil &&
		(errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		v, err = loadAndStore()
	}
	if err != nil {
		return zero, err
	}
	// 共用结果里只放过 T; T 是接口类型且回源得到 nil 时 v 为 nil, 按零值返回
	out, _ := v.(T)
	return out, nil
}
