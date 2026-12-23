package service

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// 解开的时刻从策略本身推: 差一秒之前还锁着, 到了就不锁。
func TestReleasedAt_与策略一致(t *testing.T) {
	now := time.Date(2031, 3, 10, 12, 0, 0, 0, time.UTC)
	for name, p := range map[string]localauth.BackoffPolicy{
		"默认": localauth.DefaultPolicy(),
		"别的": {Threshold: 3, Ceiling: 7, DecayInterval: 41 * time.Second},
	} {
		for count := 1; count < 40; count++ {
			for _, ago := range []time.Duration{0, time.Second, 4 * time.Minute, 7 * time.Minute, time.Hour} {
				s := localauth.FailureState{Count: count, LastFailAt: now.Add(-ago)}
				at, ok := releasedAt(p, s, now)
				if !p.Blocked(s, now) {
					if !ok || !at.Equal(now) {
						t.Fatalf("%s: 没锁着应立刻可用, 实际 %v %v", name, at, ok)
					}
					continue
				}
				if !ok || p.Blocked(s, at) || !p.Blocked(s, at.Add(-time.Second)) {
					t.Fatalf("%s: 次数 %d 过了 %v, 推出 %v 不对", name, count, ago, at.Sub(now))
				}
			}
		}
	}
	if _, ok := releasedAt(alwaysBlocked{}, localauth.FailureState{Count: 1}, now); ok {
		t.Fatal("永远不解开的策略不能编一个时刻出来")
	}
}

type alwaysBlocked struct{}

func (alwaysBlocked) Blocked(localauth.FailureState, time.Time) bool { return true }

// 真的守卫、真的表: 输错到锁住 → 列得出 → 解锁 → 不再锁着。
func TestLockout_从输错到解锁(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, user := f.user("boss", model.StatusActive, managePerm), f.user("Alice", model.StatusActive)
	hash, _ := bcrypt.GenerateFromPassword([]byte("right"), bcrypt.MinCost)
	guard, err := localauth.New(localauth.TrustCloudflare(), localauth.AdmitAll(),
		repository.NewFailureStore(f.db, repository.TableFailureIP), repository.NewFailureStore(f.db, repository.TableFailureAccount),
		localauth.WithCost(bcrypt.MinCost), localauth.WithPolicy(f.svc.cfg.LockPolicy))
	if err != nil {
		t.Fatal(err)
	}
	login := func(ip, name, password string) bool {
		out, err := guard.Login(ctx, ip, name, password, func(_ context.Context, n string) (string, bool, error) {
			return string(hash), n == "alice" || n == "ALICE", nil
		})
		return err == nil && out.Allowed
	}
	secret := "myRealPassw0rd"
	for i := range 12 {
		login("203.0.113.9", map[bool]string{true: "alice", false: "ALICE"}[i%2 == 0], "wrong") // 大小写不同算同一个
		login("203.0.113.10", secret, "wrong")                                                  // 把密码填进了用户名
	}
	f.exec("INSERT INTO login_failures_ip (`key`, count, first_fail_at, last_fail_at) VALUES ('send:ip:203.0.113.77', 19, NOW(), NOW())")
	f.exec("INSERT INTO login_failures_account (`key`, count, first_fail_at, last_fail_at) VALUES ('send:register:a@example.com', 19, NOW(), NOW()), ('few', 3, NOW(), NOW()), ('longago', 50, '2020-01-01', '2020-01-01')")

	got, err := f.svc.ListLockouts(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Accounts) != 1 || got.Accounts[0].Account.ID != user || got.Accounts[0].State.Count != 10 {
		t.Fatalf("应只列出对得上的那个账号, 实际 %+v", got.Accounts)
	}
	if got.UnknownNames != 1 {
		t.Fatalf("对不上账号的用户名应有 1 个, 实际 %d", got.UnknownNames)
	}
	if len(got.Addresses) != 2 {
		t.Fatalf("应有两个 IP (不含发码限制), 实际 %+v", got.Addresses)
	}
	at := got.Accounts[0].ReleasedAt
	if at == nil || f.svc.cfg.LockPolicy.Blocked(got.Accounts[0].State, *at) || !f.svc.cfg.LockPolicy.Blocked(got.Accounts[0].State, at.Add(-2*time.Second)) {
		t.Fatalf("自动解开的时刻不对: %v", at)
	}
	if login("203.0.113.9", "alice", "right") {
		t.Fatal("这个 IP 锁着时密码对也不该登得上")
	}

	if released, err := f.svc.ReleaseAddressLockout(ctx, admin, "203.0.113.9"); err != nil || !released {
		t.Fatalf("解锁 IP 失败: %v %v", released, err)
	}
	ops := f.operations()
	if last := ops[len(ops)-1]; last.Action != "user.lockout_release" || last.TargetType != "address" || last.TargetID != "203.0.113.9" {
		t.Fatalf("操作记录不对: %+v", last)
	}
	if released, err := f.svc.ReleaseAccountLockout(ctx, admin, user); err != nil || !released {
		t.Fatalf("解锁账号失败: %v %v", released, err)
	}
	f.lastOperation(2, "user.lockout_release", user, map[string]any{"locked": false, "failures": 0.0})
	if got, _ := f.svc.ListLockouts(ctx, admin); len(got.Accounts) != 0 || len(got.Addresses) != 1 {
		t.Fatalf("解锁后不该还在, 实际 %+v", got)
	}
	if !login("203.0.113.9", "alice", "right") {
		t.Fatal("解锁后应马上能登")
	}
	// 没锁着的再解: 说没有, 不记
	for _, do := range []func() (bool, error){
		func() (bool, error) { return f.svc.ReleaseAccountLockout(ctx, admin, user) },
		func() (bool, error) { return f.svc.ReleaseAddressLockout(ctx, admin, "203.0.113.200") },
	} {
		if released, err := do(); err != nil || released {
			t.Fatalf("没锁着应给 false, 实际 %v %v", released, err)
		}
	}
	f.lastOperation(2, "user.lockout_release", user, nil)
	if _, err := f.svc.ReleaseAccountLockout(ctx, admin, binuuid.MustNew()); err != ErrUserNotFound {
		t.Fatalf("不存在的账号, 实际 %v", err)
	}
}

func TestLoginAttempts(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, user := f.user("boss", model.StatusActive, managePerm), f.user("one", model.StatusActive)
	f.svc.now = func() time.Time { return time.Date(2031, 3, 10, 12, 0, 0, 0, time.FixedZone("JST", 9*3600)) }
	add := func(id binuuid.ID, at, status, reason, device string) {
		f.exec("INSERT INTO user_logins (user_id, login_time, ip_address, device_info, login_status, failure_reason) VALUES (?,?,'203.0.113.5',?,?,?)", id, at, device, status, reason)
	}
	gone := binuuid.MustNew()
	add(user, "2031-03-10 09:00:00", "成功", "", "Chrome · macOS")
	add(user, "2031-03-10 10:00:00", "失败", "密码错误", "Chrome · macOS")
	add(admin, "2031-03-09 10:00:00", "成功", "", "Chrome · macOS")
	add(gone, "2031-03-08 10:00:00", "成功", "", "")
	add(admin, "2031-01-01 10:00:00", "成功", "", "Safari · iOS") // 在设备统计的天数之外

	p, err := f.svc.ListLoginAttempts(ctx, admin, repository.LoginFilter{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 5 || p.Counts != (repository.LoginCounts{Succeeded: 4, Failed: 1}) || len(p.Attempts) != 5 || p.KeptDays != 180 || p.PageCount != 1 {
		t.Fatalf("数不对: %+v", p)
	}
	if a := p.Attempts[0]; a.Account == nil || a.Account.ID != user || a.FailureReason != "密码错误" || a.IPAddress != "203.0.113.5" ||
		!a.LoginTime.Equal(time.Date(2031, 3, 10, 1, 0, 0, 0, time.UTC)) {
		t.Errorf("最新的一条不对: %+v", a)
	}
	if p.Attempts[3].Account != nil {
		t.Errorf("账号不在了应为空, 实际 %+v", p.Attempts[3].Account)
	}
	if len(p.Devices) != 2 || p.Devices[0] != (repository.DeviceCount{Name: "Chrome · macOS", Count: 2}) || p.Devices[1].Name != "" {
		t.Errorf("设备分布不对: %+v", p.Devices)
	}
	if len(p.Accounts) != 2 {
		t.Errorf("有记录的账号应有 2 个, 实际 %+v", p.Accounts)
	}
	p, err = f.svc.ListLoginAttempts(ctx, admin, repository.LoginFilter{Status: model.LoginStatusSuccess, UserID: user}, 1)
	if err != nil || p.Total != 1 || p.Counts != (repository.LoginCounts{Succeeded: 1, Failed: 1}) || len(p.Attempts) != 1 {
		t.Errorf("按账号与结果筛不对: %+v %v", p, err)
	}
}
