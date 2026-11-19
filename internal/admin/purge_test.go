package admin

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/geass/pkg/cache"
)

// prefixCache 记下被请求删除的前缀, 并模拟 Redis 里已有的 key。
type prefixCache struct {
	keys    []string
	deleted []string
}

func (c *prefixCache) Get(context.Context, string) ([]byte, bool)         { return nil, false }
func (c *prefixCache) Set(context.Context, string, []byte, time.Duration) {}
func (c *prefixCache) Close() error                                       { return nil }
func (c *prefixCache) DeleteByPrefix(_ context.Context, prefix string) (int, error) {
	c.deleted = append(c.deleted, prefix)
	n := 0
	for _, k := range c.keys {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			n++
		}
	}
	return n, nil
}

// 后台按类型清缓存时, 清的必须是 media 缓存里真实存在的 key ——
// 管理表里的类型名 (ura_anime) 与缓存里的资源名 (uraanime) 不同, 直接拼前缀会清 0 个却报成功。
// 阳性对照: 名字本来就一致的 anime 照样清得到。
func Test清缓存_按类型清到真实的key(t *testing.T) {
	keys := []string{
		cache.OptsKey("uraanime", "ListUsedMakers"),
		cache.OptsKey("uraanime", "ListUsedSeries"),
		cache.OptsKey("anime", "ListUsedStudios"),
	}
	for _, tc := range []struct {
		adminType string
		want      int64
	}{{"ura_anime", 2}, {"anime", 1}} {
		c := &prefixCache{keys: keys}
		s := NewService(nil, c, true)
		n, err := s.PurgeMediaCache(context.Background(), tc.adminType)
		if err != nil {
			t.Fatal(err)
		}
		if n != tc.want {
			t.Errorf("清 %s 应删 %d 个 key, 实际 %d (请求的前缀 %v)", tc.adminType, tc.want, n, c.deleted)
		}
	}
}
