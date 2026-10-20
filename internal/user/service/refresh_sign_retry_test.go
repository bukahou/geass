package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// flakyAuth 前 failures 次签发失败, 之后成功; 记下调用次数。
type flakyAuth struct {
	failures int32
	calls    atomic.Int32
}

func (f *flakyAuth) Sign(context.Context, map[string]any, time.Duration) (*client.SignResult, error) {
	if f.calls.Add(1) <= f.failures {
		return nil, errors.New("unavailable: dial tcp: connection refused")
	}
	return &client.SignResult{Token: "access", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

// activeUserRepo 只实现 Refresh 用到的 GetByID; 其余方法被调到会 panic (嵌入的 nil 接口)。
type activeUserRepo struct {
	repository.UserRepository
	user *model.User
}

func (r activeUserRepo) GetByID(context.Context, binuuid.ID) (*model.User, error) { return r.user, nil }

// newRefreshFixture 用 localauth 的内存会话存储装出真实的轮换语义, 签好一条会话。
func newRefreshFixture(t *testing.T, auth client.AuthClient) (*authService, *localauth.SessionGuard, string, string) {
	t.Helper()
	signRetryDelays = []time.Duration{time.Millisecond, time.Millisecond} // 测试不等真实退避
	t.Cleanup(func() { signRetryDelays = []time.Duration{100 * time.Millisecond, 300 * time.Millisecond} })

	uid := binuuid.MustNew()
	guard, err := localauth.NewSessionGuard(localauth.NewSessionMemStore(),
		func(context.Context, string) (localauth.AccountStatus, error) {
			return localauth.AccountStatus{Active: true}, nil
		}, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	refresh, _, err := guard.Issue(context.Background(), localauth.SessionRecord{UserID: uid.String()})
	if err != nil {
		t.Fatal(err)
	}
	svc := &authService{
		cfg:        AuthServiceConfig{AccessTokenTTL: time.Hour},
		userRepo:   activeUserRepo{user: &model.User{ID: uid, Username: "tester", Status: model.StatusActive}},
		authClient: auth,
		sessions:   guard,
	}
	return svc, guard, refresh, uid.String()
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

// ⭐ auth 一直不可用 ⇒ 续期失败, 且刚轮换出的会话被吊销 —— 不留一条谁也用不了的「登录设备」。
func Test续期_签发始终失败则吊销轮换出的会话(t *testing.T) {
	auth := &flakyAuth{failures: 99}
	svc, guard, refresh, uid := newRefreshFixture(t, auth)

	if _, err := svc.Refresh(context.Background(), refresh, ""); err == nil {
		t.Fatal("auth 不可用时续期不该成功")
	}
	if got := auth.calls.Load(); got != int32(len(signRetryDelays)+1) {
		t.Fatalf("重试次数不对: 签了 %d 次, 期望 %d", got, len(signRetryDelays)+1)
	}
	sessions, err := guard.List(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 0 {
		t.Fatalf("签发失败后仍留着 %d 条会话 —— 应被吊销", len(sessions))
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
