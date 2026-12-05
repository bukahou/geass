package cache

import (
	"context"
	"time"
)

// noopCache 是"没有缓存"的实现: 永远未命中, 写入丢弃。
//
// 存在的意义不是占位, 而是让【本地开发与生产走同一条代码路径】——
// 装饰器、key 拼接、回源逻辑全都照常执行, 只是命中率恒为 0。
// 若改用 if cache != nil 之类的分支, 本地跑到的就是另一条路径, 线上才第一次执行缓存代码。
type noopCache struct{}

// NewNoopCache 构造"无缓存"实现 (本地开发 / 缓存被显式关闭时用)。
func NewNoopCache() Cache { return noopCache{} }

func (noopCache) Get(context.Context, string) ([]byte, bool)          { return nil, false }
func (noopCache) Set(context.Context, string, []byte, time.Duration)  {}
func (noopCache) DeleteByPrefix(context.Context, string) (int, error) { return 0, nil }
func (noopCache) Incr(context.Context, string) (int64, error)         { return 0, nil }
func (noopCache) Close() error                                        { return nil }
