package admin

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"connectrpc.com/connect"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/internal/testdb"

	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/identity"
)

// prefixCache 记下被请求删除的前缀, 并模拟 Redis 里已有的 key。
type prefixCache struct {
	keys    []string
	deleted []string
}

func (c *prefixCache) Get(context.Context, string) ([]byte, bool)         { return nil, false }
func (c *prefixCache) Set(context.Context, string, []byte, time.Duration) {}
func (c *prefixCache) Close() error                                       { return nil }
func (c *prefixCache) Incr(context.Context, string) (int64, error)        { return 0, nil }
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
		cache.OptsKey("anime", "used_seasons"),
	}
	for _, tc := range []struct {
		adminType string
		want      int64
	}{{"ura_anime", 2}, {"anime", 1}} {
		c := &prefixCache{keys: keys}
		s := NewService(nil, c, true, time.Hour)
		n, err := s.PurgeMediaCache(context.Background(), tc.adminType)
		if err != nil {
			t.Fatal(err)
		}
		if n != tc.want {
			t.Errorf("清 %s 应删 %d 个 key, 实际 %d (请求的前缀 %v)", tc.adminType, tc.want, n, c.deleted)
		}
	}
}

// 没有查询缓存的类型 (音乐) 按类型清: 报 ErrNoMediaCache, 一个前缀都不删 ——
// 空资源名拼出的是整个 media 缓存的前缀, 落下去就成了「清全部」。
// 阳性对照: 同一个缓存上清 anime 照常删到。
func Test清缓存_没有缓存的类型拒绝且不删(t *testing.T) {
	c := &prefixCache{keys: []string{cache.OptsKey("anime", "used_seasons")}}
	s := NewService(nil, c, true, time.Hour)
	n, err := s.PurgeMediaCache(context.Background(), "album")
	if !errors.Is(err, ErrNoMediaCache) {
		t.Fatalf("清 album 期望 ErrNoMediaCache, 得到 %v", err)
	}
	if n != 0 || len(c.deleted) != 0 {
		t.Fatalf("清 album 不应删任何前缀, 实际删了 %v (n=%d)", c.deleted, n)
	}
	if n, err := s.PurgeMediaCache(context.Background(), "anime"); err != nil || n != 1 {
		t.Fatalf("阳性对照: 清 anime 应删 1 个, 得到 n=%d err=%v", n, err)
	}

	api := NewAPI(s, nil, nil, nil, nil)
	req := connect.NewRequest(&adminv1.PurgeMediaCacheRequest{Resource: "album"})
	req.Header().Set(MetadataKeyPermissions, "user:manage")
	req.Header().Set(identity.HeaderUserID, "00000000-0000-0000-0000-000000000001")
	if _, err := api.PurgeMediaCache(context.Background(), req); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("清 album 期望 InvalidArgument, 得到 %v (%v)", connect.CodeOf(err), err)
	}
}

type auditEvents struct{ events []string }

func (a *auditEvents) Enabled(context.Context, slog.Level) bool { return true }
func (a *auditEvents) Handle(_ context.Context, r slog.Record) error {
	r.Attrs(func(at slog.Attr) bool {
		if at.Key == "event" {
			a.events = append(a.events, at.Value.String())
		}
		return true
	})
	return nil
}
func (a *auditEvents) WithAttrs([]slog.Attr) slog.Handler { return a }
func (a *auditEvents) WithGroup(string) slog.Handler      { return a }

// 清缓存要留审计事件 (谁清了哪类、删了多少)。
func Test清缓存_留审计事件(t *testing.T) {
	rec := &auditEvents{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })

	api := NewAPI(NewService(NewRepository(testdb.OpenIsolated(t, "admin_operations")), &prefixCache{keys: []string{cache.OptsKey("anime", "x")}}, true, time.Hour), nil, nil, nil, nil)
	req := connect.NewRequest(&adminv1.PurgeMediaCacheRequest{Resource: "anime"})
	req.Header().Set(MetadataKeyPermissions, "user:manage")
	req.Header().Set(identity.HeaderUserID, "01a0ffff-0000-7000-8000-00000000f001")
	if _, err := api.PurgeMediaCache(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(rec.events) != 1 || rec.events[0] != "media_cache.purged" {
		t.Fatalf("应有一条 media_cache.purged 审计事件, 实际 %v", rec.events)
	}
}

// downCache 模拟配了 Redis 但此刻连不上: 每次删除都报错。
type downCache struct{ prefixCache }

func (c *downCache) DeleteByPrefix(context.Context, string) (int, error) {
	return 0, errors.New("dial tcp: connection refused")
}

// 配了 Redis 但此刻连不上: 清缓存回 Unavailable (与没配同属「清不了」), 不是参数错误。
// 阳性对照: 类型名写错仍是参数错误。
func Test清缓存_Redis连不上回Unavailable(t *testing.T) {
	api := NewAPI(NewService(nil, &downCache{}, true, time.Hour), nil, nil, nil, nil)
	req := connect.NewRequest(&adminv1.PurgeMediaCacheRequest{Resource: "anime"})
	req.Header().Set(MetadataKeyPermissions, "user:manage")
	req.Header().Set(identity.HeaderUserID, "00000000-0000-0000-0000-000000000001")
	_, err := api.PurgeMediaCache(context.Background(), req)
	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("Redis 连不上时期望 Unavailable, 得到 %v (%v)", connect.CodeOf(err), err)
	}

	bad := connect.NewRequest(&adminv1.PurgeMediaCacheRequest{Resource: "不存在的类型"})
	bad.Header().Set(MetadataKeyPermissions, "user:manage")
	bad.Header().Set(identity.HeaderUserID, "00000000-0000-0000-0000-000000000001")
	_, err = api.PurgeMediaCache(context.Background(), bad)
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("类型名写错期望 InvalidArgument, 得到 %v (%v)", connect.CodeOf(err), err)
	}
}
