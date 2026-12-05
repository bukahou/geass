package revocationstore

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/pkg/redistarget"
)

// memStore 是测试用的内存纪元存储。
type memStore struct {
	mu     sync.Mutex
	epochs map[string]time.Time
}

func (m *memStore) LoadEpoch(_ context.Context, userID string) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.epochs[userID]
	return e, ok, nil
}

func (m *memStore) SaveEpoch(_ context.Context, userID string, epoch time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.epochs[userID]; !ok || epoch.After(cur) {
		m.epochs[userID] = epoch
	}
	return nil
}

func TestOpenOptional_没配置返回nil(t *testing.T) {
	for _, kind := range []string{"", "none"} {
		s, err := OpenOptional(context.Background(), redistarget.Target{Kind: kind}, "p:", time.Hour)
		if err != nil || s != nil {
			t.Fatalf("kind=%q: 期望 (nil, nil), 得到 (%v, %v)", kind, s, err)
		}
	}
}

func TestOpenOptional_配置写错拒绝(t *testing.T) {
	cases := []struct {
		name string
		tg   redistarget.Target
		ttl  time.Duration
	}{
		{"URL 解析失败", redistarget.Target{Kind: "redis", URL: "://x"}, time.Hour},
		{"Sentinel 缺地址", redistarget.Target{Kind: "redis-sentinel", MasterName: "m"}, time.Hour},
		{"未知形态", redistarget.Target{Kind: "memcached"}, time.Hour},
		{"TTL 非正", redistarget.Target{Kind: "redis", URL: "redis://127.0.0.1:1/0"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := OpenOptional(context.Background(), tc.tg, "p:", tc.ttl)
			if err == nil {
				t.Fatalf("配置写错却装配成功: %v", s)
			}
		})
	}
}

// 真实的 gokit 构造函数 + 连不上的地址: 照常返回存储, 读写报 ErrUnavailable,
// 判定器放行并发出降级事件 (旧实现在这里返回 error, 服务拒绝启动)。
func TestOpenOptional_连不上照常启动并放行(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := OpenOptional(ctx, redistarget.Target{Kind: "redis", URL: "redis://127.0.0.1:1/0"}, "p:", time.Hour)
	if err != nil {
		t.Fatalf("连不上不该是装配错误: %v", err)
	}
	if s == nil {
		t.Fatal("配了 Redis 却返回 nil, 判定器会被当成未启用")
	}
	if _, _, err := s.LoadEpoch(ctx, "u1"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("LoadEpoch 期望 ErrUnavailable, 得到 %v", err)
	}
	if err := s.SaveEpoch(ctx, "u1", time.Now()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("SaveEpoch 期望 ErrUnavailable, 得到 %v", err)
	}

	var events atomic.Int32
	checker := localauth.NewRevocationChecker(s, localauth.WithRevocationAudit(
		func(context.Context, localauth.AuditEvent) { events.Add(1) }))
	if !checker.Enabled() {
		t.Fatal("配了 Redis 的判定器应报告已启用")
	}
	if checker.IsRevoked(ctx, "u1", time.Now()) {
		t.Fatal("连不上时应放行 (fail-open)")
	}
	if events.Load() != 1 {
		t.Fatalf("放行必须留痕, 期望 1 条降级事件, 得到 %d", events.Load())
	}
}

// 前两次连不上、第三次连上: 连上后吊销立即生效, 之前的读写不影响之后。
func TestOpenWith_后台重连连上后换入(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	real := &memStore{epochs: map[string]time.Time{}}
	var calls atomic.Int32
	build := func() (localauth.RevocationStore, error) {
		if calls.Add(1) < 3 {
			return nil, errors.New("dial tcp: connection refused")
		}
		return real, nil
	}
	s := openWith(ctx, build, time.Millisecond, 4*time.Millisecond, "redis")
	if _, ok := s.(*reconnecting); !ok {
		t.Fatalf("首次连不上应返回重连存储, 得到 %T", s)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		if err := s.SaveEpoch(ctx, "u1", time.Unix(2000, 0)); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("2 秒内没有连上, build 调用 %d 次", calls.Load())
		}
		time.Sleep(time.Millisecond)
	}
	checker := localauth.NewRevocationChecker(s)
	if !checker.IsRevoked(ctx, "u1", time.Unix(1999, 0)) {
		t.Fatal("连上之后, 纪元之前签发的 token 应判为已吊销")
	}
	if checker.IsRevoked(ctx, "u1", time.Unix(2000, 0)) {
		t.Fatal("与纪元同一秒签发的 token 不应判为已吊销")
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("连上后应停止重试, build 期望 3 次, 得到 %d", got)
	}
}

func TestOpenWith_首次连上直接返回真存储(t *testing.T) {
	real := &memStore{epochs: map[string]time.Time{}}
	s := openWith(context.Background(), func() (localauth.RevocationStore, error) { return real, nil },
		time.Millisecond, time.Millisecond, "redis")
	if s != localauth.RevocationStore(real) {
		t.Fatalf("首次连上应原样返回, 得到 %T", s)
	}
}

func TestOpenWith_ctx结束停止重试(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	build := func() (localauth.RevocationStore, error) {
		calls.Add(1)
		return nil, errors.New("dial tcp: connection refused")
	}
	openWith(ctx, build, time.Millisecond, time.Millisecond, "redis")
	time.Sleep(20 * time.Millisecond)
	cancel()
	time.Sleep(10 * time.Millisecond)
	after := calls.Load()
	time.Sleep(20 * time.Millisecond)
	if calls.Load() != after {
		t.Fatalf("ctx 结束后仍在重试: %d → %d", after, calls.Load())
	}
}
