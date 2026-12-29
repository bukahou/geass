package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/permission"
	"github.com/bukahou/gokit/localauth"
)

// 后台账号管理的落库测试: 权限、状态、设备、操作记录都对着真的表验。

const (
	adultPerm  = "content:adult"
	managePerm = "user:manage"
)

type accountFixture struct {
	t     *testing.T
	db    *gorm.DB
	svc   *accountAdmin
	guard *localauth.SessionGuard
	epoch *memEpochs
	cache *memPermCache
}

// memEpochs 吊销纪元的替身; err 非空时写不进去。
type memEpochs struct {
	mu  sync.Mutex
	at  map[string]time.Time
	err error
}

func (m *memEpochs) LoadEpoch(_ context.Context, id string) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	at, ok := m.at[id]
	return at, ok, nil
}

func (m *memEpochs) AdvanceEpoch(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	if at.After(m.at[id]) {
		m.at[id] = at
	}
	return nil
}

func (m *memEpochs) PurgeEpochs(context.Context, time.Time) (int64, error) { return 0, nil }

// revoked 这个人此刻签出的令牌已经失效。
func (m *memEpochs) revoked(id binuuid.ID, issuedAt time.Time) bool {
	at, found, _ := m.LoadEpoch(context.Background(), id.String())
	return found && issuedAt.Before(at)
}

func newAccountFixture(t *testing.T, db *gorm.DB) *accountFixture {
	t.Helper()
	if db == nil {
		db = testdb.OpenIsolated(t, "users", "user_permissions", "user_sessions", "user_logins", "identities", "admin_operations", "idp_local_counters", "idp_local_codes", "idp_local_flows")
	}
	users := repository.NewUserRepository(db)
	guard, err := localauth.NewSessionGuard(repository.NewSessionStore(db), NewAccountStatusFunc(users), 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	f := &accountFixture{t: t, db: db, guard: guard, epoch: &memEpochs{at: map[string]time.Time{}}, cache: newMemPermCache()}
	kernel, counters, _ := testKernel(t, db, f.epoch)
	recent, err := NewRecentAuth(repository.NewSessionRepository(db), kernel.Policy())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewAccountAdminService(AccountAdminConfig{
		Repo: repository.NewAccountAdminRepository(db), Users: users, Sessions: guard,
		Permissions: repository.NewPermissionRepository(db), PermCache: f.cache,
		Kernel: kernel.Admin, Recent: recent, Counters: counters, LockRules: kernel.ThrottleRules(), RevokesAccess: true,
		AccessTTL: 15 * time.Minute, LoginsKeptFor: 180 * 24 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.svc = svc.(*accountAdmin)
	return f
}

func (f *accountFixture) exec(q string, args ...any) {
	f.t.Helper()
	if err := f.db.Exec(q, args...).Error; err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
}

func (f *accountFixture) user(username string, status model.Status, perms ...string) binuuid.ID {
	f.t.Helper()
	id := binuuid.MustNew()
	f.exec("INSERT INTO users (id, username, kind, status, password_hash, created_at, updated_at) VALUES (?,?,?,?,'x',NOW(),NOW())", id, username, model.KindLocal, status)
	for _, p := range perms {
		f.exec("INSERT INTO user_permissions (user_id, permission, granted_at) VALUES (?,?,NOW())", id, p)
	}
	return id
}

func (f *accountFixture) device(id binuuid.ID, name string) (token, sessionID string) {
	f.t.Helper()
	token, rec, err := f.guard.Issue(context.Background(), localauth.SessionRecord{UserID: id.String(), DeviceInfo: name})
	if err != nil {
		f.t.Fatal(err)
	}
	return token, rec.ID
}

func (f *accountFixture) perms(id binuuid.ID) permission.Set {
	f.t.Helper()
	perms, err := repository.NewPermissionRepository(f.db).ListByUserID(context.Background(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return permission.NewSet(perms)
}

type loggedOperation struct {
	Action, TargetType, TargetID string
	ActorID                      binuuid.ID
	BeforeState, AfterState      string
}

func (f *accountFixture) operations() []loggedOperation {
	f.t.Helper()
	var rows []loggedOperation
	if err := f.db.Raw("SELECT action, target_type, target_id, actor_id, before_state, after_state FROM admin_operations ORDER BY created_at, id").Scan(&rows).Error; err != nil {
		f.t.Fatal(err)
	}
	return rows
}

// lastOperation 最后一条记录的改后是 want 的样子, 并且一共有 total 条。
func (f *accountFixture) lastOperation(total int, action string, target binuuid.ID, want map[string]any) {
	f.t.Helper()
	ops := f.operations()
	if len(ops) != total {
		f.t.Fatalf("应有 %d 条操作记录, 实际 %d: %+v", total, len(ops), ops)
	}
	last := ops[total-1]
	var after map[string]any
	if err := json.Unmarshal([]byte(last.AfterState), &after); err != nil {
		f.t.Fatal(err)
	}
	if last.Action != action || last.TargetType != "user" || last.TargetID != target.String() {
		f.t.Fatalf("操作记录不对: %+v", last)
	}
	for k, v := range want {
		if after[k] != v {
			f.t.Fatalf("改后的 %s 应是 %v, 实际 %v", k, v, last.AfterState)
		}
	}
}

func protection(err error) ProtectionReason {
	var p *ProtectedError
	if errors.As(err, &p) {
		return p.Reason
	}
	return 0
}

func TestAccountAdmin_给与收权限(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, user := f.user("boss", model.StatusActive, managePerm), f.user("one", model.StatusActive)

	if perms, _ := f.svc.cachedPermissions(ctx, user); len(perms) != 0 {
		t.Fatal("一开始没有权限")
	}
	if err := f.svc.GrantPermission(ctx, Operator{ID: admin}, user, adultPerm); err != nil {
		t.Fatal(err)
	}
	// 立刻生效: 缓存里刚放进去的旧值不能再被读到
	if perms, _ := f.svc.cachedPermissions(ctx, user); !permission.NewSet(perms).Has(adultPerm) {
		t.Fatalf("给完应立刻有, 实际 %v", perms)
	}
	f.lastOperation(1, "user.permission_grant", user, map[string]any{"permission": adultPerm, "granted": true})

	// 已经有的再给一次: 成功, 不记
	if err := f.svc.GrantPermission(ctx, Operator{ID: admin}, user, adultPerm); err != nil {
		t.Fatal(err)
	}
	f.lastOperation(1, "user.permission_grant", user, nil)

	if err := f.svc.RevokePermission(ctx, admin, user, adultPerm); err != nil {
		t.Fatal(err)
	}
	if perms, _ := f.svc.cachedPermissions(ctx, user); len(perms) != 0 {
		t.Fatalf("收回应立刻没有, 实际 %v", perms)
	}
	f.lastOperation(2, "user.permission_revoke", user, map[string]any{"permission": adultPerm, "granted": false})

	// 本来就没有的再收一次; 不存在的账号收权照旧算成功 (幂等), 都不记
	for _, id := range []binuuid.ID{user, binuuid.MustNew()} {
		if err := f.svc.RevokePermission(ctx, admin, id, adultPerm); err != nil {
			t.Fatal(err)
		}
	}
	f.lastOperation(2, "user.permission_revoke", user, nil)

	if err := f.svc.GrantPermission(ctx, Operator{ID: admin}, binuuid.MustNew(), adultPerm); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("给不存在的账号应报不存在, 实际 %v", err)
	}
	if err := f.svc.GrantPermission(ctx, Operator{ID: admin}, user, "content:adul"); !errors.Is(err, ErrInvalidPermission) {
		t.Fatalf("不认识的权限应拒绝, 实际 %v", err)
	}
	if err := f.svc.GrantPermission(ctx, Operator{ID: user}, admin, adultPerm); !errors.Is(err, ErrNotAdmin) {
		t.Fatalf("不是管理员应拒绝, 实际 %v", err)
	}
}

// 过期的权限等于没有: 再给一次要真的生效。
func TestAccountAdmin_过期的权限再给一次(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, user := f.user("boss", model.StatusActive, managePerm), f.user("one", model.StatusActive, adultPerm)
	f.exec("UPDATE user_permissions SET expires_at = '2020-01-01' WHERE user_id = ?", user)
	if err := f.svc.GrantPermission(ctx, Operator{ID: admin}, user, adultPerm); err != nil {
		t.Fatal(err)
	}
	if !f.perms(user).Has(adultPerm) {
		t.Fatal("给完还是没有")
	}
	f.lastOperation(1, "user.permission_grant", user, map[string]any{"granted": true})
}

func TestAccountAdmin_不能改的拦住(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin := f.user("boss", model.StatusActive, managePerm)
	other := f.user("other", model.StatusActive, managePerm)
	root := f.user("root", model.StatusActive, "*")
	plain := f.user("plain", model.StatusActive)

	for _, tc := range []struct { // 按次序: 后面两条会真的改到
		name string
		do   func() error
		want ProtectionReason
	}{
		{"给自己", func() error { return f.svc.GrantPermission(ctx, Operator{ID: admin}, admin, adultPerm) }, ProtectedSelf},
		{"收自己的管理员", func() error { return f.svc.RevokePermission(ctx, admin, admin, managePerm) }, ProtectedSelf},
		{"封自己", func() error { return f.svc.SetStatus(ctx, admin, admin, "banned") }, ProtectedSelf},
		{"给全部权限的", func() error { return f.svc.GrantPermission(ctx, Operator{ID: admin}, root, adultPerm) }, ProtectedWildcard},
		{"收全部权限", func() error { return f.svc.RevokePermission(ctx, admin, root, "*") }, ProtectedWildcard},
		{"封全部权限的", func() error { return f.svc.SetStatus(ctx, admin, root, "banned") }, ProtectedWildcard},
		{"直接封管理员", func() error { return f.svc.SetStatus(ctx, admin, other, "banned") }, ProtectedManager},
		{"停用管理员", func() error { return f.svc.SetStatus(ctx, admin, other, "inactive") }, ProtectedManager},
		{"给别人管理员", func() error { return f.svc.GrantPermission(ctx, f.operator(admin, 0), plain, managePerm) }, 0},
		{"收别人的管理员", func() error { return f.svc.RevokePermission(ctx, admin, other, managePerm) }, 0},
		{"全部权限的收别人", func() error { return f.svc.GrantPermission(ctx, Operator{ID: root}, plain, adultPerm) }, 0},
	} {
		before := len(f.operations())
		err := tc.do()
		if protection(err) != tc.want || (tc.want == 0 && err != nil) {
			t.Errorf("%s: 应是 %v, 实际 %v", tc.name, tc.want, err)
		}
		if tc.want != 0 && len(f.operations()) != before {
			t.Errorf("%s: 没改成却记了操作", tc.name)
		}
	}
	if !f.perms(root).Has("*") || !f.perms(admin).Has(managePerm) {
		t.Fatal("被拦的还是改到了")
	}
	// 先收掉管理员, 再封就可以
	if err := f.svc.RevokePermission(ctx, admin, other, managePerm); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SetStatus(ctx, admin, other, "banned"); err != nil {
		t.Fatalf("收掉管理员之后应能封: %v", err)
	}
}

// 两个管理员同时互相撤: 不管谁先, 最后总要剩一个能进后台的。
func TestAccountAdmin_同时互相撤总剩一个(t *testing.T) {
	db := testdb.Open(t)
	f, ctx := newAccountFixture(t, db), context.Background()
	tag := binuuid.MustNew().String()[24:]
	a, b := f.user("race-a-"+tag, model.StatusActive, managePerm), f.user("race-b-"+tag, model.StatusActive, managePerm)
	t.Cleanup(func() {
		for _, id := range []binuuid.ID{a, b} {
			f.exec("DELETE FROM user_permissions WHERE user_id = ?", id)
			f.exec("DELETE FROM admin_operations WHERE actor_id = ?", id)
			f.exec("DELETE FROM users WHERE id = ?", id)
		}
	})
	for round := range 20 {
		for _, id := range []binuuid.ID{a, b} {
			f.exec("INSERT IGNORE INTO user_permissions (user_id, permission, granted_at) VALUES (?,?,NOW())", id, managePerm)
			f.svc.invalidatePermissions(ctx, id)
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, pair := range [][2]binuuid.ID{{a, b}, {b, a}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = f.svc.RevokePermission(ctx, pair[0], pair[1], managePerm)
			}()
		}
		wg.Wait()
		left := 0
		for _, id := range []binuuid.ID{a, b} {
			if f.perms(id).Has(managePerm) {
				left++
			}
		}
		if left != 1 {
			t.Fatalf("第 %d 轮剩 %d 个管理员 (%v / %v)", round, left, errs[0], errs[1])
		}
		if (errs[0] == nil) == (errs[1] == nil) || (errs[0] != nil && !errors.Is(errs[0], ErrNotAdmin)) || (errs[1] != nil && !errors.Is(errs[1], ErrNotAdmin)) {
			t.Fatalf("第 %d 轮应一个成功、另一个被告知不是管理员, 实际 %v / %v", round, errs[0], errs[1])
		}
	}
}

func TestAccountAdmin_封禁与解封(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, user := f.user("boss", model.StatusActive, managePerm), f.user("one", model.StatusActive)
	refresh, _ := f.device(user, "Chrome · macOS")
	issuedAt := time.Now()

	if err := f.svc.SetStatus(ctx, admin, user, "banned"); err != nil {
		t.Fatal(err)
	}
	f.lastOperation(1, "user.status", user, map[string]any{"status": "banned"})
	if _, err := f.guard.Refresh(ctx, refresh); err == nil {
		t.Fatal("封禁后续期令牌还能用")
	}
	if !f.epoch.revoked(user, issuedAt) {
		t.Fatal("封禁后已发出的访问令牌应立刻失效")
	}
	if err := f.svc.SetStatus(ctx, admin, user, "banned"); err != nil {
		t.Fatal(err)
	}
	f.lastOperation(1, "user.status", user, nil) // 已封的再封不记
	if err := f.svc.SetStatus(ctx, admin, user, "active"); err != nil {
		t.Fatal(err)
	}
	f.lastOperation(2, "user.status", user, map[string]any{"status": "active"})
	if err := f.svc.SetStatus(ctx, admin, user, "gone"); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("不认识的状态应拒绝, 实际 %v", err)
	}
	if err := f.svc.SetStatus(ctx, admin, binuuid.MustNew(), "banned"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("不存在的账号应报不存在, 实际 %v", err)
	}
}

func TestAccountAdmin_退出设备(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, user := f.user("boss", model.StatusActive, managePerm), f.user("one", model.StatusActive)
	laptop, laptopID := f.device(user, "Chrome · macOS")
	phone, _ := f.device(user, "Safari · iOS")
	mine, mineID := f.device(admin, "Edge · Windows")
	id := func(s string) int64 { var n int64; _ = json.Unmarshal([]byte(s), &n); return n }

	if err := f.svc.RevokeDevice(ctx, admin, user, id(laptopID), mineID); err != nil {
		t.Fatal(err)
	}
	f.lastOperation(1, "user.device_revoke", user, map[string]any{"name": "Chrome · macOS", "count": 0.0})
	if _, err := f.guard.Refresh(ctx, laptop); err == nil {
		t.Fatal("退出的那台还能续期")
	}
	out, err := f.guard.Refresh(ctx, phone)
	if err != nil {
		t.Fatalf("另一台不该受影响: %v", err)
	}
	for name, sid := range map[string]int64{"已经退出的": id(laptopID), "别人的": id(mineID), "不存在的": 987654321} {
		if err := f.svc.RevokeDevice(ctx, admin, user, sid, mineID); !errors.Is(err, ErrDeviceNotFound) {
			t.Errorf("%s应报不在登录中, 实际 %v", name, err)
		}
	}
	if err := f.svc.RevokeDevice(ctx, admin, admin, id(mineID), mineID); protection(err) != ProtectedSelf {
		t.Errorf("正在用的这一台不能在这里退, 实际 %v", err)
	}
	if _, err := f.svc.RevokeDevices(ctx, admin, admin); protection(err) != ProtectedSelf {
		t.Errorf("自己的设备不能在这里全部退出, 实际 %v", err)
	}
	if _, err := f.guard.Refresh(ctx, mine); err != nil {
		t.Fatalf("自己的不该受影响: %v", err)
	}
	f.lastOperation(1, "user.device_revoke", user, nil)

	issuedAt := time.Now()
	f.device(user, "Firefox · Linux")
	got, err := f.svc.RevokeDevices(ctx, admin, user)
	if err != nil || got.Count != 2 || !got.AtOnce {
		t.Fatalf("应退出 2 台并立刻生效, 实际 %+v %v", got, err)
	}
	f.lastOperation(2, "user.device_revoke_all", user, map[string]any{"count": 0.0})
	if _, err := f.guard.Refresh(ctx, out.NewRefreshToken); err == nil {
		t.Fatal("全部退出后还能续期")
	}
	if !f.epoch.revoked(user, issuedAt) {
		t.Fatal("全部退出后已发出的访问令牌应失效")
	}
	// 一台都没有了: 不记, 但仍推进吊销 (手里可能还有没到期的访问令牌)
	if got, err := f.svc.RevokeDevices(ctx, admin, user); err != nil || got.Count != 0 {
		t.Fatalf("没有设备时应退出 0 台, 实际 %+v %v", got, err)
	}
	f.lastOperation(2, "user.device_revoke_all", user, nil)

	// 吊销写不进去: 说实话, 不能说成立刻生效
	f.device(user, "Firefox · Linux")
	f.epoch.err = errors.New("连不上")
	if got, err := f.svc.RevokeDevices(ctx, admin, user); err != nil || got.Count != 1 || got.AtOnce {
		t.Fatalf("吊销失败时应说要等到期, 实际 %+v %v", got, err)
	}
}

// 记录写不进去时, 什么都不能改到。
func TestAccountAdmin_记不上就不改(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, user := f.user("boss", model.StatusActive, managePerm), f.user("one", model.StatusActive)
	refresh, sid := f.device(user, "Chrome · macOS")
	f.counter(localaccount.CounterLoginAccount, "one", 12, time.Now())
	f.exec("DROP TABLE admin_operations")
	var sessionID int64
	_ = json.Unmarshal([]byte(sid), &sessionID)
	for name, do := range map[string]func() error{
		"给权限":  func() error { return f.svc.GrantPermission(ctx, Operator{ID: admin}, user, adultPerm) },
		"封禁":   func() error { return f.svc.SetStatus(ctx, admin, user, "banned") },
		"退出单台": func() error { return f.svc.RevokeDevice(ctx, admin, user, sessionID, "") },
		"全部退出": func() error { _, err := f.svc.RevokeDevices(ctx, admin, user); return err },
		"解锁":   func() error { _, err := f.svc.ReleaseAccountLockout(ctx, admin, user); return err },
	} {
		if err := do(); err == nil {
			t.Errorf("%s: 记不上应报错, 实际 %v", name, err)
		}
	}
	u, _ := repository.NewUserRepository(f.db).GetByID(ctx, user)
	var failures int
	f.db.Raw("SELECT fail_count FROM idp_local_counters").Scan(&failures)
	if f.perms(user).Has(adultPerm) || u.Status != model.StatusActive || failures != 12 {
		t.Fatalf("没记上却改了: 权限 %v 状态 %v 失败次数 %d", f.perms(user), u.Status, failures)
	}
	if _, err := f.guard.Refresh(ctx, refresh); err != nil {
		t.Fatalf("没记上却把设备退出了: %v", err)
	}
}

func TestAccountAdmin_列表(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin := f.user("boss", model.StatusActive, managePerm)
	adult := f.user("adult", model.StatusActive, adultPerm)
	editor := f.user("editor", model.StatusActive, "content:manage") // 没有列出来的权限
	banned := f.user("banned", model.StatusBanned)
	stopped := f.user("stopped", model.StatusInactive)
	expired := f.user("expired", model.StatusActive, adultPerm)
	f.exec("UPDATE user_permissions SET expires_at = '2020-01-01' WHERE user_id = ?", expired)
	f.exec("UPDATE users SET kind = ?, password_hash = NULL, display_name = '甲', avatar_url = 'https://a.example/1.png', last_login_at = '2031-03-02' WHERE id = ?", model.KindThirdParty, adult)
	f.exec("INSERT INTO identities (user_id, provider, subject, created_at) VALUES (?, 'google', 'one', NOW())", adult)
	f.exec("UPDATE users SET last_login_at = '2031-03-01' WHERE id = ?", admin)
	f.device(adult, "a")
	f.device(adult, "b")
	_, dead := f.device(adult, "c")
	f.exec("UPDATE user_sessions SET is_valid = 0 WHERE id = ?", dead)
	_, old := f.device(admin, "d")
	f.exec("UPDATE user_sessions SET expires_at = '2020-01-01' WHERE id = ?", old)

	page, err := f.svc.ListAccounts(ctx, admin, repository.AccountsAll, 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 6 || page.Counts != (repository.AccountCounts{All: 6, Privileged: 2, Blocked: 2}) || page.PageCount != 1 || len(page.Accounts) != 6 {
		t.Fatalf("数不对: %+v", page)
	}
	first, second := page.Accounts[0], page.Accounts[1]
	if first.ID != adult || first.Name != "甲" || first.Kind != model.KindThirdParty || first.Devices != 2 || first.Self || len(first.Permissions) != 1 || first.ProviderName != "Google" {
		t.Errorf("最近登录的在前, 实际 %+v", first)
	}
	if second.ID != admin || !second.Self || second.Name != "boss" || second.Devices != 0 || second.Kind != model.KindLocal || second.ProviderName != "" {
		t.Errorf("第二个应是自己, 实际 %+v", second)
	}
	for _, a := range page.Accounts {
		if a.ID == editor && len(a.Permissions) != 0 {
			t.Errorf("没有列出来的权限不显示, 实际 %v", a.Permissions)
		}
	}
	ids := func(filter repository.AccountFilter) map[binuuid.ID]bool {
		p, err := f.svc.ListAccounts(ctx, admin, filter, 1)
		if err != nil {
			t.Fatal(err)
		}
		out := map[binuuid.ID]bool{}
		for _, a := range p.Accounts {
			out[a.ID] = true
		}
		if int(p.Total) != len(out) {
			t.Errorf("总数 %d 与行数 %d 不同", p.Total, len(out))
		}
		return out
	}
	if got := ids(repository.AccountsPrivileged); len(got) != 2 || !got[admin] || !got[adult] {
		t.Errorf("有权限的不对: %v", got)
	}
	if got := ids(repository.AccountsBlocked); len(got) != 2 || !got[banned] || !got[stopped] {
		t.Errorf("不能登录的不对: %v", got)
	}
	if far, err := f.svc.ListAccounts(ctx, admin, repository.AccountsAll, 9); err != nil || len(far.Accounts) != 0 || far.Total != 6 {
		t.Errorf("超过最后一页给空列表, 实际 %+v %v", far, err)
	}
	if _, err := f.svc.ListAccounts(ctx, adult, repository.AccountsAll, 1); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("不是管理员应拒绝, 实际 %v", err)
	}
}

func TestAccountAdmin_侧板说清能改什么(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin := f.user("boss", model.StatusActive, managePerm)
	_, mine := f.device(admin, "Edge")
	for name, tc := range map[string]struct {
		target   binuuid.ID
		editable bool
		action   StatusAction
		note     string
		all      bool
	}{
		"自己":     {admin, false, StatusFixed, "自己的权限和状态，要由另一位管理员来改", false},
		"全部权限":   {f.user("root", model.StatusActive, "*"), false, StatusFixed, "有全部权限的账号，不能在这里改", true},
		"管理员":    {f.user("other", model.StatusActive, managePerm), true, StatusFixed, "要封禁这个账号，先关掉它的「管理员」", true},
		"普通":     {f.user("plain", model.StatusActive), true, StatusBan, "", true},
		"已封禁":    {f.user("banned", model.StatusBanned), true, StatusUnban, "", true},
		"封着的管理员": {f.user("late", model.StatusBanned, managePerm), true, StatusUnban, "", true},
	} {
		d, err := f.svc.GetAccount(ctx, admin, tc.target, mine)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Switches) != 2 || d.Switches[0].Label != "私密内容" || d.Switches[1].Label != "管理员" {
			t.Fatalf("%s: 开关不对 %+v", name, d.Switches)
		}
		if d.Switches[0].Editable != tc.editable || d.StatusAction != tc.action || d.ProtectedNote != tc.note || d.CanRevokeAll != tc.all || !d.RevokesAtOnce {
			t.Errorf("%s: 实际 %+v", name, d)
		}
	}
	d, _ := f.svc.GetAccount(ctx, admin, admin, mine)
	if len(d.DeviceList) != 1 || d.CurrentDevice != mine {
		t.Errorf("自己的设备要认得出正在用的这台, 实际 %+v", d)
	}
	if _, err := f.svc.GetAccount(ctx, admin, binuuid.MustNew(), mine); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("不存在的账号, 实际 %v", err)
	}
}

func TestAccountAdmin_按名字找(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin := f.user("boss", model.StatusActive, managePerm)
	one, two, three := f.user("Alice", model.StatusActive), f.user("bob", model.StatusActive), f.user("carol", model.StatusActive)
	f.exec("UPDATE users SET display_name = '小明' WHERE id = ?", one)
	f.exec("UPDATE users SET display_name = '重名' WHERE id IN (?,?)", two, three)
	f.exec("UPDATE users SET display_name = 'carol' WHERE id = ?", one)
	for name, want := range map[string]binuuid.ID{" alice ": one, "carol": three, "重名": binuuid.Nil, "bo": binuuid.Nil, "": binuuid.Nil} {
		got, err := f.svc.FindAccount(ctx, admin, name)
		wantOne := want
		if name == "重名" { // carol 改了显示名以后只剩一个
			wantOne = two
			f.exec("UPDATE users SET display_name = '重名' WHERE id = ?", three)
			if got, _ = f.svc.FindAccount(ctx, admin, name); got != binuuid.Nil {
				t.Errorf("有几个人重名时不猜, 实际 %v", got)
			}
			f.exec("UPDATE users SET display_name = '别的' WHERE id = ?", three)
			got, err = f.svc.FindAccount(ctx, admin, name)
		}
		if err != nil || got != wantOne {
			t.Errorf("%q: 应是 %v, 实际 %v %v", name, wantOne, got, err)
		}
	}
}
