package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// counter 直接写一条失败计数。
func (f *accountFixture) counter(dim localaccount.CounterDimension, key string, count int, decayFrom time.Time) {
	f.t.Helper()
	f.exec("INSERT INTO idp_local_counters (dimension, counter_key, fail_count, first_fail_at, decay_from) VALUES (?,?,?,?,?)",
		string(dim), []byte(key), count, decayFrom.Add(-time.Minute).Unix(), decayFrom.Unix())
}

// 算不算锁着只看登录用的那一份规则: 次数够但早已衰减完的、没到次数的都不列; 同一个人的几条合成一条, 取最晚解开的。
func TestListLockouts(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, alice := f.user("boss", model.StatusActive, managePerm), f.user("Alice", model.StatusActive)
	f.user("few", model.StatusActive)
	f.user("longago", model.StatusActive)
	now := time.Now().Truncate(time.Second)
	f.svc.now = func() time.Time { return now }

	f.counter(localaccount.CounterLoginAccount, "Alice", 10, now.Add(-3*time.Minute))
	f.counter(localaccount.CounterLoginAccount, "ALICE", 12, now.Add(-time.Minute))
	f.counter(localaccount.CounterLoginAccount, "\x00fold:alice", 11, now)
	f.counter(localaccount.CounterLoginAccount, "few", 9, now)
	f.counter(localaccount.CounterLoginAccount, "longago", 12, now.Add(-10*time.Hour))
	f.counter(localaccount.CounterLoginAccount, "Hunter2!", 30, now)
	f.counter(localaccount.CounterSendAddress, "alice", 30, now) // 发码的限量不是登录锁定
	f.counter(localaccount.CounterLoginSource, "203.0.113.9", 50, now)
	f.counter(localaccount.CounterLoginSource, "203.0.113.10", 49, now)

	got, err := f.svc.ListLockouts(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Accounts) != 1 || got.Accounts[0].Account.ID != alice || got.Accounts[0].Failures != 12 || !got.Accounts[0].LastFailedAt.Equal(now) {
		t.Fatalf("应只列出锁着的那一个人, 实际 %+v", got.Accounts)
	}
	rules := f.svc.cfg.LockRules
	latest := time.Time{}
	for count, from := range map[int]time.Time{10: now.Add(-3 * time.Minute), 12: now.Add(-time.Minute), 11: now} {
		until := rules.Hold(localaccount.CounterLoginAccount, localaccount.CounterState{Count: count, FirstFailAt: from.Add(-time.Minute), DecayFrom: from}, now).LockedUntil
		if until.After(latest) {
			latest = until
		}
	}
	if at := got.Accounts[0].ReleasedAt; !at.Equal(latest) || !at.After(now) {
		t.Errorf("要等最晚的那条解开: 得到 %v, 期望 %v", at, latest)
	}
	if got.UnknownNames != 1 {
		t.Errorf("对不上账号的应有 1 个, 实际 %d", got.UnknownNames)
	}
	if len(got.Addresses) != 1 || got.Addresses[0].Address != "203.0.113.9" || got.Addresses[0].Failures != 50 {
		t.Errorf("锁着的来源不对: %+v", got.Addresses)
	}
	if _, err := f.svc.ListLockouts(ctx, alice); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("不是管理员应拒绝, 实际 %v", err)
	}
}

func TestReleaseLockout(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, alice, bob := f.user("boss", model.StatusActive, managePerm), f.user("Alice", model.StatusActive), f.user("bob", model.StatusActive)
	now := time.Now()
	for _, key := range []string{"Alice", "ALICE", "alice", "\x00fold:alice", "bob"} {
		f.counter(localaccount.CounterLoginAccount, key, 12, now)
	}
	f.counter(localaccount.CounterLoginSource, "203.0.113.9", 60, now)
	f.counter(localaccount.CounterLoginSource, "2001:db8:1:2::", 60, now)

	if released, err := f.svc.ReleaseAccountLockout(ctx, admin, alice); err != nil || !released {
		t.Fatalf("解锁账号: %v %v", released, err)
	}
	f.lastOperation(1, "user.lockout_release", alice, map[string]any{"locked": false, "failures": 0.0})
	left, err := f.svc.ListLockouts(ctx, admin)
	if err != nil || len(left.Accounts) != 1 || left.Accounts[0].Account.ID != bob {
		t.Fatalf("只该解开那一个人的 (换着大小写提交的也一起): %+v %v", left.Accounts, err)
	}
	// 来源: 列表里的键原样交回来, 或给一个完整的 IPv6 地址, 都认
	for i, address := range []string{"203.0.113.9", "2001:db8:1:2:aaaa::1"} {
		if released, err := f.svc.ReleaseAddressLockout(ctx, admin, address); err != nil || !released {
			t.Fatalf("解锁来源 %s: %v %v", address, released, err)
		}
		if ops := f.operations(); len(ops) != i+2 || ops[i+1].TargetType != "address" || !strings.HasPrefix(address, strings.TrimSuffix(ops[i+1].TargetID, "::")) {
			t.Fatalf("操作记录不对: %+v", ops)
		}
	}
	if left, _ := f.svc.ListLockouts(ctx, admin); len(left.Addresses) != 0 {
		t.Errorf("来源还锁着: %+v", left.Addresses)
	}

	// 没锁着的再解: 说没有, 不记
	for name, do := range map[string]func() (bool, error){
		"账号":    func() (bool, error) { return f.svc.ReleaseAccountLockout(ctx, admin, alice) },
		"来源":    func() (bool, error) { return f.svc.ReleaseAddressLockout(ctx, admin, "203.0.113.9") },
		"不是地址的": func() (bool, error) { return f.svc.ReleaseAddressLockout(ctx, admin, "nonsense") },
	} {
		if released, err := do(); err != nil || released {
			t.Errorf("%s没锁着应给 false, 实际 %v %v", name, released, err)
		}
	}
	if n := len(f.operations()); n != 3 {
		t.Errorf("没锁着的不该记, 实际 %d 条", n)
	}
	if _, err := f.svc.ReleaseAccountLockout(ctx, admin, binuuid.MustNew()); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("不存在的账号, 实际 %v", err)
	}
}

type brokenCounters struct{ localaccount.CounterStore }

func (brokenCounters) ResetCounter(context.Context, localaccount.CounterDimension, string) error {
	return errors.New("数据库断开了")
}

// 先写操作记录再解锁, 两件事不在同一个事务里: 没解成时要再记一条「还锁着」, 不能留下一条说解开了的假记录。
func TestReleaseLockout_没解成也要记上(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, alice := f.user("boss", model.StatusActive, managePerm), f.user("alice", model.StatusActive)
	f.counter(localaccount.CounterLoginAccount, "alice", 12, time.Now())
	f.counter(localaccount.CounterLoginSource, "203.0.113.9", 60, time.Now())
	f.svc.cfg.Counters = brokenCounters{f.svc.cfg.Counters}
	for i, do := range []func() (bool, error){
		func() (bool, error) { return f.svc.ReleaseAccountLockout(ctx, admin, alice) },
		func() (bool, error) { return f.svc.ReleaseAddressLockout(ctx, admin, "203.0.113.9") },
	} {
		if _, err := do(); err == nil {
			t.Fatal("没解成应报错")
		}
		ops := f.operations()
		if len(ops) != 2*(i+1) {
			t.Fatalf("应记两条, 实际 %+v", ops)
		}
		for j, locked := range []bool{false, true} {
			var after struct {
				Locked bool `json:"locked"`
			}
			if err := json.Unmarshal([]byte(ops[2*i+j].AfterState), &after); err != nil || after.Locked != locked {
				t.Errorf("第 %d 条的改后应是 locked=%v, 实际 %s", j+1, locked, ops[2*i+j].AfterState)
			}
		}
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
