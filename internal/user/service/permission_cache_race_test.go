package service

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// memPermCache 进程内的 cache.Cache 替身: Get / Set / Incr / DeleteByPrefix 的语义与 Redis 实现一致 (TTL 不模拟)。
type memPermCache struct {
	mu sync.Mutex
	kv map[string][]byte
	n  map[string]int64
}

func newMemPermCache() *memPermCache {
	return &memPermCache{kv: map[string][]byte{}, n: map[string]int64{}}
}

func (c *memPermCache) Get(_ context.Context, key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.kv[key]; ok {
		return v, true
	}
	return nil, false
}

func (c *memPermCache) Set(_ context.Context, key string, val []byte, _ time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kv[key] = val
}

func (c *memPermCache) Incr(_ context.Context, key string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n[key]++
	c.kv[key] = []byte(strconv.FormatInt(c.n[key], 10))
	return c.n[key], nil
}

func (c *memPermCache) DeleteByPrefix(_ context.Context, prefix string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for k := range c.kv {
		if strings.HasPrefix(k, prefix) {
			delete(c.kv, k)
			delete(c.n, k)
			n++
		}
	}
	return n, nil
}

func (c *memPermCache) Close() error { return nil }

// pausingPermRepo 的 ListByUserID 在读完库之后、返回之前停住 (pause 非 nil 时), 用来卡出「读到旧值」的那个时刻。
type pausingPermRepo struct {
	repository.PermissionRepository
	mu      sync.Mutex
	perms   []string
	readOut chan struct{} // 读完库时通知
	resume  chan struct{} // 放行返回
}

func (r *pausingPermRepo) ListByUserID(context.Context, binuuid.ID) ([]string, error) {
	r.mu.Lock()
	got := append([]string(nil), r.perms...)
	pause := r.readOut != nil
	r.mu.Unlock()
	if pause {
		r.readOut <- struct{}{}
		<-r.resume
	}
	return got, nil
}

func (r *pausingPermRepo) Revoke(_ context.Context, _ binuuid.ID, permission string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.perms[:0]
	for _, p := range r.perms {
		if p != permission {
			out = append(out, p)
		}
	}
	r.perms = out
	return nil
}

// ⭐ 撤权竞态: 读者未命中 → 读到旧权限 → (撤权: 改库 + 失效缓存) → 读者把旧权限写回缓存。
// 写回的旧值在下一次读取时【不得】被命中 —— 否则撤掉的权限要等缓存 TTL (5 分钟) 才失效。
// 阳性对照: 不发生撤权时, 读者写进缓存的值照常被下一次读取命中 (缓存仍然有效)。
func Test权限缓存_撤权期间回写的旧值不会被读到(t *testing.T) {
	ctx := context.Background()
	uid, err := binuuid.Parse("019af000-1205-7000-8000-00000000c0aa")
	if err != nil {
		t.Fatal(err)
	}

	repo := &pausingPermRepo{perms: []string{"content:adult"}, readOut: make(chan struct{}), resume: make(chan struct{})}
	c := newMemPermCache()
	s := &userService{cache: c, permRepo: repo}

	done := make(chan []string)
	go func() {
		p, err := s.cachedPermissions(ctx, uid)
		if err != nil {
			t.Error(err)
		}
		done <- p
	}()
	<-repo.readOut // 读者已读到旧权限, 还没写回缓存

	// 撤权: 改库, 再失效缓存 (RevokePermission 的顺序)
	if err := repo.Revoke(ctx, uid, "content:adult"); err != nil {
		t.Fatal(err)
	}
	s.invalidatePermissions(ctx, uid)

	repo.mu.Lock()
	repo.readOut = nil // 之后的读取不再停
	repo.mu.Unlock()
	close(repo.resume)
	if old := <-done; len(old) != 1 {
		t.Fatalf("竞态里的读者应拿到撤权前的值 (它读库在撤权之前), 实际 %v", old)
	}

	got, err := s.cachedPermissions(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("⛔ 撤权后读到了竞态写回的旧权限 %v —— 撤掉的权限要等缓存 TTL 才失效", got)
	}

	// 阳性对照: 没有撤权时缓存照常命中 (库变了也读缓存里的值)
	repo.mu.Lock()
	repo.perms = []string{"content:manage"}
	repo.mu.Unlock()
	if p, _ := s.cachedPermissions(ctx, uid); len(p) != 0 {
		t.Fatalf("没有失效时应命中缓存 (空集), 实际 %v —— 缓存没起作用", p)
	}
}
