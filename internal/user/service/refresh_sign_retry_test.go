package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/gokit/localauth"
)

// flakyAuth 前 failures 次签发失败, 之后成功; 记下调用次数与最后一次要签的内容。
type flakyAuth struct {
	failures int32
	calls    atomic.Int32
	claims   atomic.Pointer[authv1.AccessClaims]
}

func (f *flakyAuth) Sign(_ context.Context, claims *authv1.AccessClaims, _ time.Duration) (*client.SignResult, error) {
	f.claims.Store(claims)
	if f.calls.Add(1) <= f.failures {
		return nil, errors.New("unavailable: dial tcp: connection refused")
	}
	return &client.SignResult{Token: "access", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

// newRefreshFixture 用 localauth 的内存会话存储装出真实的续期编排, 签好一条会话。
func newRefreshFixture(t *testing.T, auth *flakyAuth) (*authService, *localauth.SessionGuard, string, string) {
	t.Helper()
	env := newRefreshEnv(t, refreshStores[0].open, auth)
	return env.svc, env.guard, env.issue(t), env.uid
}

// ⭐ auth 抖一下 (前两次失败) ⇒ 重试后续期成功, 用户无感。
func Test续期_签发短暂失败会重试(t *testing.T) {
	auth := &flakyAuth{failures: 2}
	svc, _, refresh, _ := newRefreshFixture(t, auth)

	res, err := svc.Refresh(context.Background(), refresh, "")
	if err != nil {
		t.Fatalf("auth 只抖了两次, 续期却失败: %v", err)
	}
	if res.AccessToken != "access" || res.RefreshToken == "" || res.RefreshToken == refresh {
		t.Fatalf("续期结果不对: %+v", res)
	}
	if got := auth.calls.Load(); got != 3 {
		t.Fatalf("应签 3 次 (2 败 1 成), 实际 %d 次", got)
	}
}

// auth 一直不可用 ⇒ 按上限重试后失败 (旧 refresh 仍有效, 见 Test续期_签发失败不动旧refresh)。
func Test续期_签发始终失败按上限重试(t *testing.T) {
	auth := &flakyAuth{failures: 99}
	svc, _, refresh, _ := newRefreshFixture(t, auth)

	if _, err := svc.Refresh(context.Background(), refresh, ""); err == nil {
		t.Fatal("auth 不可用时续期不该成功")
	}
	if got := auth.calls.Load(); got != int32(len(signRetryDelays)+1) {
		t.Fatalf("重试次数不对: 签了 %d 次, 期望 %d", got, len(signRetryDelays)+1)
	}
}

// 调用方已取消 ⇒ 不再重试 (不为一个没人等的请求反复打 auth)。
func Test续期_调用方取消不重试(t *testing.T) {
	auth := &flakyAuth{failures: 99}
	svc, _, refresh, _ := newRefreshFixture(t, auth)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = svc.Refresh(ctx, refresh, "")
	if got := auth.calls.Load(); got > 1 {
		t.Fatalf("调用方已取消仍重试了 %d 次", got)
	}
}
