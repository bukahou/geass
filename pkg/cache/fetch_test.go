package cache

import (
	"context"
	"errors"
	"testing"
	"time"
)

// stubCache 可控地模拟命中 / 未命中 / 故障, 用于锁住 Fetch 的降级语义。
type stubCache struct {
	store      map[string][]byte
	failGet    bool // 模拟读故障 (实现内部吞掉 → 表现为未命中)
	setCalls   int
	getCalls   int
	lastSetTTL time.Duration
}

func newStub() *stubCache { return &stubCache{store: map[string][]byte{}} }

func (s *stubCache) Get(_ context.Context, k string) ([]byte, bool) {
	s.getCalls++
	if s.failGet {
		return nil, false
	}
	v, ok := s.store[k]
	return v, ok
}
func (s *stubCache) Set(_ context.Context, k string, v []byte, ttl time.Duration) {
	s.setCalls++
	s.lastSetTTL = ttl
	s.store[k] = v
}
func (s *stubCache) DeleteByPrefix(context.Context, string) (int, error) { return 0, nil }
func (s *stubCache) Close() error                                        { return nil }
func (s *stubCache) Incr(context.Context, string) (int64, error)         { return 0, nil }

func TestFetchMissThenHit(t *testing.T) {
	c := newStub()
	loads := 0
	load := func() ([]int64, error) { loads++; return []int64{1, 2, 3}, nil }

	got, err := Fetch(context.Background(), c, "k", time.Hour, load)
	if err != nil || len(got) != 3 {
		t.Fatalf("首次取值失败: %v %v", got, err)
	}
	if loads != 1 || c.setCalls != 1 {
		t.Fatalf("首次应回源并写缓存, 实际 loads=%d sets=%d", loads, c.setCalls)
	}

	got2, err := Fetch(context.Background(), c, "k", time.Hour, load)
	if err != nil || len(got2) != 3 || got2[2] != 3 {
		t.Fatalf("二次取值失败: %v %v", got2, err)
	}
	if loads != 1 {
		t.Errorf("二次应命中缓存不回源, 实际回源 %d 次", loads)
	}
}

// 缓存故障必须降级为"未命中", 而不是让业务失败 —— 这是本包的第一条设计约束。
func TestFetchDegradesWhenCacheBroken(t *testing.T) {
	c := newStub()
	c.failGet = true
	loads := 0

	got, err := Fetch(context.Background(), c, "k", time.Hour,
		func() ([]string, error) { loads++; return []string{"a"}, nil })

	if err != nil {
		t.Fatalf("缓存故障不该让业务失败, 实际返回 error: %v", err)
	}
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("应回源拿到真实值, 实际 %v", got)
	}
	if loads != 1 {
		t.Errorf("缓存故障时应回源一次, 实际 %d 次", loads)
	}
}

// 回源失败绝不能被写进缓存 —— 否则一次数据库抖动会被固化整个 TTL。
func TestFetchNeverCachesFailure(t *testing.T) {
	c := newStub()
	wantErr := errors.New("数据库炸了")

	_, err := Fetch(context.Background(), c, "k", time.Hour,
		func() ([]int64, error) { return nil, wantErr })

	if !errors.Is(err, wantErr) {
		t.Fatalf("应原样返回回源错误, 实际 %v", err)
	}
	if c.setCalls != 0 {
		t.Errorf("失败结果不该写缓存, 实际写了 %d 次", c.setCalls)
	}
	if len(c.store) != 0 {
		t.Errorf("缓存不该有内容, 实际 %v", c.store)
	}
}

// 缓存里残留旧格式数据时, 应当按未命中回源并覆盖, 而不是让请求报错。
func TestFetchFallsBackOnCorruptValue(t *testing.T) {
	c := newStub()
	c.store["k"] = []byte(`{"这不是":"一个数组"}`) // 类型对不上 []int64
	loads := 0

	got, err := Fetch(context.Background(), c, "k", time.Hour,
		func() ([]int64, error) { loads++; return []int64{7}, nil })

	if err != nil {
		t.Fatalf("脏数据不该让业务失败, 实际 %v", err)
	}
	if loads != 1 || len(got) != 1 || got[0] != 7 {
		t.Fatalf("应回源拿到真实值, 实际 loads=%d got=%v", loads, got)
	}
	if c.setCalls != 1 {
		t.Errorf("应把新值写回覆盖脏数据, 实际写了 %d 次", c.setCalls)
	}
}

// noop 实现必须行为等价于"没有缓存": 恒未命中, 每次都回源。
func TestNoopAlwaysMisses(t *testing.T) {
	c := NewNoopCache()
	loads := 0
	for i := 0; i < 3; i++ {
		if _, err := Fetch(context.Background(), c, "k", time.Hour,
			func() ([]int64, error) { loads++; return []int64{1}, nil }); err != nil {
			t.Fatalf("noop 下不该出错: %v", err)
		}
	}
	if loads != 3 {
		t.Errorf("noop 应每次都回源, 实际 %d 次", loads)
	}
}

func TestOptsKey(t *testing.T) {
	got := OptsKey("Anime", "ListUsedTagIDs")
	want := "geass:media:opts:anime:listusedtagids"
	if got != want {
		t.Errorf("key 拼接: 期望 %q 实际 %q", want, got)
	}
	if len(PrefixOpts) == 0 || got[:len(PrefixOpts)] != PrefixOpts {
		t.Errorf("key 必须以 PrefixOpts 开头, 否则手动刷新按前缀清不掉它")
	}
}

// 一个 key 属于哪个资源, 与拼 key 的函数互为逆: 状态页按它把条数分到各类。
func TestResourceOf(t *testing.T) {
	for key, want := range map[string]string{
		OptsKey(ResourceUraAnime, "ListUsedMakers"):         "uraanime",
		OptsKeyArg(ResourceTag, "ListByType", "anime"):      "tag",
		OptsKeyIDs(ResourceAV, "ListByIDs", []int64{1, 2}):  "av",
		"geass:media:list:anime:abc":                        "",
		"geass:perm:00000000-0000-0000-0000-000000000001:0": "",
	} {
		if got := resourceOf(key); got != want {
			t.Errorf("%s 应属于 %q, 实际 %q", key, want, got)
		}
	}
}
