package revocationstore

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/gokit/localauth"
	previousstore "github.com/bukahou/gokit/localauth/redisstore"

	"github.com/bukahou/geass/internal/testredis"
	"github.com/bukahou/geass/pkg/redistarget"
)

const testUser = "01a0ffff-0000-7000-8000-00000000e001"

func TestOpenOptional_没配置返回nil(t *testing.T) {
	for _, kind := range []string{"", "none", "noop"} {
		s, err := OpenOptional(context.Background(), redistarget.Target{Kind: kind}, "geass:revoke:")
		if err != nil || s != nil {
			t.Fatalf("kind=%q: 期望 (nil, nil), 得到 (%v, %v)", kind, s, err)
		}
	}
}

func TestOpenOptional_配置写错拒绝(t *testing.T) {
	reachable := redistarget.Target{Kind: "redis", URL: "redis://127.0.0.1:1/0"}
	for name, tc := range map[string]struct {
		target redistarget.Target
		prefix string
	}{
		"URL 解析失败":     {redistarget.Target{Kind: "redis", URL: "://x"}, "geass:revoke:"},
		"Sentinel 缺地址": {redistarget.Target{Kind: "redis-sentinel", MasterName: "m"}, "geass:revoke:"},
		"未知形态":         {redistarget.Target{Kind: "memcached"}, "geass:revoke:"},
		"前缀为空":         {reachable, ""},
		"前缀没有分隔符":      {reachable, "geassrevoke"},
	} {
		if s, err := OpenOptional(context.Background(), tc.target, tc.prefix); err == nil || s != nil {
			t.Errorf("%s: 应拒绝, 得到 (%v, %v)", name, s, err)
		}
	}
}

// 配了但连不上: 照常给出存储 (服务起得来) 并留一条日志; 读写都如实报错, 网关据此放行并发降级事件。
func TestOpenOptional_连不上也起得来(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	for name, target := range map[string]redistarget.Target{
		"单实例":      {Kind: "redis", URL: "redis://127.0.0.1:1/0"},
		"Sentinel": {Kind: "redis-sentinel", MasterName: "m", SentinelAddrs: []string{"127.0.0.1:1"}},
	} {
		logs.Reset()
		ctx := context.Background()
		store, err := OpenOptional(ctx, target, "geass:revoke:")
		if err != nil || store == nil {
			t.Fatalf("%s: 连不上不该拒绝启动: (%v, %v)", name, store, err)
		}
		if !strings.Contains(logs.String(), "连不上 Redis") {
			t.Errorf("%s: 启动时应留一条日志, 实际 %q", name, logs.String())
		}
		started := time.Now()
		if _, _, err := store.LoadEpoch(ctx, testUser); err == nil {
			t.Errorf("%s: 读不到却没有报错, 会被当成「没有纪元」", name)
		}
		if name == "单实例" && time.Since(started) > 100*time.Millisecond {
			t.Errorf("Redis 停着时一次读花了 %v, 每个已登录的请求都要跟着等", time.Since(started))
		}
		if err := store.AdvanceEpoch(ctx, testUser, time.Now()); err == nil {
			t.Errorf("%s: 没写进去却没有报错", name)
		}
		var events []audit.Kind
		checker := localaccount.NewRevocationChecker(store, localaccount.WithRevocationEvents(func(_ context.Context, e audit.Event) {
			events = append(events, e.Kind)
		}))
		if checker.IsRevoked(ctx, account.UserID(testUser), time.Now()) || len(events) != 1 || events[0] != audit.SessionRevocationCheckUnavailable {
			t.Errorf("%s: 应放行并留痕, 事件 %v", name, events)
		}
	}
}

// 换版期间新旧版本同时在跑: 键与值的格式互认 —— 旧版本吊销的新版本认, 新版本吊销的旧版本也认, 谁都不把对方的往回拨。
func TestStore_与上一版互认(t *testing.T) {
	url, client, prefix := testredis.Open(t)
	ctx := context.Background()
	current, err := OpenOptional(ctx, redistarget.Target{Kind: "redis", URL: url}, prefix)
	if err != nil {
		t.Fatal(err)
	}
	old, err := previousstore.NewRedisRevocationStore(url, prefix, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	newChecker := localaccount.NewRevocationChecker(current)
	oldChecker := localauth.NewRevocationChecker(old)
	base := time.Now().Truncate(time.Second)
	agree := func(step, user string, issuedAt time.Time, want bool) {
		t.Helper()
		if got := newChecker.IsRevoked(ctx, account.UserID(user), issuedAt); got != want {
			t.Errorf("%s: 新版本判 %v, 期望 %v", step, got, want)
		}
		if got := oldChecker.IsRevoked(ctx, user, issuedAt); got != want {
			t.Errorf("%s: 旧版本判 %v, 期望 %v", step, got, want)
		}
	}

	agree("还没吊销过", testUser, base, false)
	if err := oldChecker.RevokeIssuedThrough(ctx, testUser, base); err != nil {
		t.Fatal(err)
	}
	agree("旧版本吊销之后, 之前签的", testUser, base, true)
	agree("旧版本吊销之后, 之后签的", testUser, base.Add(time.Second), false)

	if err := current.AdvanceEpoch(ctx, testUser, base.Add(10*time.Second)); err != nil {
		t.Fatal(err)
	}
	agree("新版本往前推之后", testUser, base.Add(9*time.Second), true)
	if err := old.SaveEpoch(ctx, testUser, base.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := current.AdvanceEpoch(ctx, testUser, base.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	agree("两边写更早的都不往回拨", testUser, base.Add(9*time.Second), true)
	agree("别的用户不受影响", "01a0ffff-0000-7000-8000-00000000e002", base, false)

	// 新版本写的要留得够久 (内核按会话的最长寿命核对)
	if ttl := client.TTL(ctx, prefix+testUser).Val(); ttl < 90*24*time.Hour {
		t.Errorf("纪元只留 %v", ttl)
	}
}

// 登出所有人: 全站纪元的键就是前缀本身; 一个人自己没有纪元时照样生效。
func TestStore_全站纪元(t *testing.T) {
	url, client, prefix := testredis.Open(t)
	ctx := context.Background()
	store, err := OpenOptional(ctx, redistarget.Target{Kind: "redis", URL: url}, prefix)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().Truncate(time.Second)
	if err := store.AdvanceEpoch(ctx, "", base); err != nil {
		t.Fatal(err)
	}
	if n := client.Exists(ctx, prefix).Val(); n != 1 {
		t.Error("全站纪元的键应是前缀本身")
	}
	checker := localaccount.NewRevocationChecker(store)
	if !checker.IsRevoked(ctx, account.UserID(testUser), base.Add(-time.Second)) || checker.IsRevoked(ctx, account.UserID(testUser), base) {
		t.Error("早于全站纪元签的应失效, 同一刻签的不应")
	}
}
