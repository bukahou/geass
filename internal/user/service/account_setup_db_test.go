package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/permission"
)

// operator 让这个人带着一条 ago 之前认证过的会话。
func (f *accountFixture) operator(id binuuid.ID, ago time.Duration) Operator {
	f.t.Helper()
	_, session := f.device(id, "Chrome")
	f.exec("UPDATE user_sessions SET authenticated_at = ? WHERE id = ?", time.Now().Add(-ago), session)
	return Operator{ID: id, SessionID: session}
}

func (f *accountFixture) thirdParty(username string, perms ...string) binuuid.ID {
	id := f.user(username, model.StatusActive, perms...)
	f.exec("UPDATE users SET kind = ?, password_hash = NULL WHERE id = ?", model.KindThirdParty, id)
	return id
}

func reauthNeeded(err error) ReauthMethod {
	if required := new(ReauthRequiredError); errors.As(err, &required) {
		return required.Method
	}
	return 0
}

// ⭐ 动手的人要最近认证过: 登录被偷走时, 光有令牌发不了设定码、也建不了号。说清该用哪种方式再认证。
func TestAccountSetup_动手的人要最近认证过(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	boss, google, plain, user := f.user("boss", model.StatusActive, managePerm), f.thirdParty("google", managePerm), f.user("plain", model.StatusActive), f.user("one", model.StatusActive)
	try := func(operator Operator) []error {
		_, issue := f.svc.IssueSetupCode(ctx, operator, user, false)
		_, create := f.svc.CreateAccount(ctx, operator, NewAccount{Username: "newbie"})
		return []error{issue, create}
	}
	for step, tc := range map[string]struct {
		operator Operator
		want     ReauthMethod
	}{
		"密码登录的, 太久了":  {f.operator(boss, 11*time.Minute), ReauthPassword},
		"第三方登录的, 太久了": {f.operator(google, 11*time.Minute), ReauthThirdParty},
		"说不出是哪条会话":    {Operator{ID: boss}, ReauthPassword},
		"拿着别人的会话编号":   {Operator{ID: boss, SessionID: f.operator(user, 0).SessionID}, ReauthPassword},
	} {
		for i, err := range try(tc.operator) {
			if reauthNeeded(err) != tc.want || localaccount.CodeOf(err) != localaccount.CodeReauthRequired {
				t.Errorf("%s (%d): 得到 %v", step, i, err)
			}
		}
	}
	for i, err := range try(f.operator(plain, 0)) {
		if !errors.Is(err, ErrNotAdmin) {
			t.Errorf("不是管理员 (%d): 得到 %v", i, err)
		}
	}
	if n := len(f.operations()); n != 0 {
		t.Errorf("都没做成, 却有 %d 条操作记录", n)
	}
	for i, operator := range []Operator{f.operator(boss, 9*time.Minute), f.operator(google, 9*time.Minute)} {
		if out, err := f.svc.IssueSetupCode(ctx, operator, user, false); err != nil || out.Code == "" {
			t.Errorf("对照: 刚认证过的应发得出 (%d): %v", i, err)
		}
	}
}

// ⭐ 给出「管理员」(与包含它的「全部权限」) 也要最近认证过: 不然偷到的登录可以先造一个管理员, 绕过上面那一道。别的权限、收回都不用。
func TestGrantPermission_给管理员要近期认证(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	boss, google, user := f.user("boss", model.StatusActive, managePerm), f.thirdParty("google", managePerm), f.user("one", model.StatusActive)
	for name, tc := range map[string]struct {
		operator Operator
		want     ReauthMethod
	}{
		"密码登录的, 太久了": {f.operator(boss, 11*time.Minute), ReauthPassword}, "第三方登录的, 太久了": {f.operator(google, 11*time.Minute), ReauthThirdParty},
		"说不出是哪条会话": {Operator{ID: boss}, ReauthPassword},
	} {
		for _, perm := range []string{managePerm, permission.All} {
			if err := f.svc.GrantPermission(ctx, tc.operator, user, perm); reauthNeeded(err) != tc.want {
				t.Errorf("%s 给 %s: 应要求再认证, 实际 %v", name, perm, err)
			}
		}
		if err := f.svc.GrantPermission(ctx, tc.operator, user, adultPerm); err != nil {
			t.Errorf("%s 给私密内容: 不用再认证, 实际 %v", name, err)
		}
	}
	if f.perms(user).Has(managePerm) {
		t.Fatal("没认证却给了")
	}
	if err := f.svc.GrantPermission(ctx, f.operator(user, 0), user, managePerm); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("不是管理员应先说不是管理员, 实际 %v", err)
	}
	for name, id := range map[string]binuuid.ID{"密码登录的": boss, "第三方登录的": google} {
		if err := f.svc.GrantPermission(ctx, f.operator(id, time.Minute), user, managePerm); err != nil {
			t.Errorf("%s 刚认证过: %v", name, err)
		}
		if !f.perms(user).Has(managePerm) {
			t.Errorf("%s 刚认证过, 却没给上", name)
		}
		if err := f.svc.RevokePermission(ctx, id, user, managePerm); err != nil {
			t.Errorf("%s 收回不用认证: %v", name, err)
		}
	}
}

// ⭐ 谁不能被重置: 自己、有全部权限的、管理员 —— 与封禁是同一套判据; 第三方账号没有密码。列表里说的与真的去发的结果一致。
func TestIssueSetupCode_谁不能(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	boss := f.user("boss", model.StatusActive, managePerm)
	operator := f.operator(boss, 0)
	targets := map[string]binuuid.ID{
		"自己": boss, "全部权限": f.user("root", model.StatusActive, "*"), "管理员": f.user("peer", model.StatusActive, managePerm),
		"第三方": f.thirdParty("google"), "封禁的": f.user("banned", model.StatusBanned), "普通": f.user("one", model.StatusActive), "只有私密内容": f.user("two", model.StatusActive, adultPerm),
	}
	notes := map[binuuid.ID]string{}
	page, err := f.svc.ListAccounts(ctx, boss, repository.AccountsAll, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range page.Accounts {
		notes[a.ID] = a.SetupCodeNote
	}
	want := map[string]struct {
		protected ProtectionReason
		code      localaccount.Code
		note      string
	}{
		"自己": {protected: ProtectedSelf, note: "自己的密码"}, "全部权限": {protected: ProtectedWildcard, note: "全部权限"}, "管理员": {protected: ProtectedManager, note: "先关掉它的「管理员」"},
		"第三方": {code: localaccount.CodeMethodNotAllowed, note: "第三方"}, "封禁的": {code: localaccount.CodeAccountDisabled, note: "不能登录"}, "普通": {}, "只有私密内容": {},
	}
	for name, id := range targets {
		_, err := f.svc.IssueSetupCode(ctx, operator, id, false)
		if protection(err) != want[name].protected || localaccount.CodeOf(err) != want[name].code {
			t.Errorf("%s: 得到 %v", name, err)
		}
		if (err == nil) != (notes[id] == "") || !strings.Contains(notes[id], want[name].note) {
			t.Errorf("%s: 列表里说 %q, 真的去发得到 %v", name, notes[id], err)
		}
		detail, err := f.svc.GetAccount(ctx, boss, id, "")
		if err != nil || detail.SetupCodeNote != notes[id] {
			t.Errorf("%s: 详情里说 %q %v, 与列表不同", name, detail.SetupCodeNote, err)
		}
		// 同一套判据: 封禁它得到的原因相同 (放在后面: 会真的封掉)
		if got := protection(f.svc.SetStatus(ctx, boss, id, "banned")); got != want[name].protected {
			t.Errorf("%s: 封禁说 %v, 发设定码说 %v", name, got, want[name].protected)
		}
	}
	if _, err := f.svc.IssueSetupCode(ctx, operator, binuuid.MustNew(), false); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("没有这个账号: 得到 %v", err)
	}
	recorded := map[string]int{}
	for _, op := range f.operations() {
		recorded[op.Action]++
	}
	if recorded["user.setup_code"] != 2 {
		t.Errorf("只有发成的 2 次该有操作记录: %v", recorded)
	}
}

// 怀疑被盗: 旧口令去掉, 全部设备退出, 发出去的访问令牌立刻失效。不选时什么都不动, 只发码。
func TestIssueSetupCode_怀疑被盗(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	operator := f.operator(f.user("boss", model.StatusActive, managePerm), 0)
	user := f.user("one", model.StatusActive)
	hash, err := bcrypt.GenerateFromPassword([]byte(knownPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	f.exec("UPDATE users SET password_hash = ? WHERE id = ?", string(hash), user)
	f.device(user, "Safari")
	f.device(user, "Chrome")
	signedBefore := time.Now()

	first, err := f.svc.IssueSetupCode(ctx, operator, user, false)
	if err != nil || first.Username != "one" || len(first.Code) != 26 || first.Revoked != nil || time.Until(first.ExpiresAt) < 23*time.Hour {
		t.Fatalf("普通的重置: %+v %v", first, err)
	}
	f.lastOperation(1, "user.setup_code", user, map[string]any{"issued": true, "revoked": false})
	if live, _ := f.guard.List(ctx, user.String()); len(live) != 2 || f.epoch.revoked(user, signedBefore) {
		t.Errorf("没选怀疑被盗, 却动了设备: %d", len(live))
	}
	if row, _ := f.svc.cfg.Repo.GetAccount(ctx, user); !row.PasswordSet {
		t.Error("没选怀疑被盗, 却去掉了旧口令")
	}

	second, err := f.svc.IssueSetupCode(ctx, operator, user, true)
	if err != nil || second.Code == first.Code || second.Revoked == nil || second.Revoked.Count != 2 || !second.Revoked.AtOnce {
		t.Fatalf("怀疑被盗: %+v %v", second, err)
	}
	if live, _ := f.guard.List(ctx, user.String()); len(live) != 0 || !f.epoch.revoked(user, signedBefore) {
		t.Errorf("设备没有全部退出: %d", len(live))
	}
	if row, _ := f.svc.cfg.Repo.GetAccount(ctx, user); row.PasswordSet {
		t.Error("旧口令还在")
	}
	f.lastOperation(2, "user.setup_code", user, map[string]any{"issued": true, "revoked": true})
	for _, op := range f.operations() {
		if op.ActorID != operator.ID || strings.Contains(op.BeforeState+op.AfterState, first.Code) || strings.Contains(op.BeforeState+op.AfterState, second.Code) {
			t.Errorf("操作记录不对, 或带着码: %+v", op)
		}
	}
}

// failingSetup 发码一律失败。
type failingSetup struct{ KernelAdmin }

func (failingSetup) IssueSetupCode(context.Context, localaccount.SetupRequest) (*localaccount.SetupCode, error) {
	return nil, localaccount.NewError(localaccount.CodeLookupUnavailable, "写不进去")
}

// 码没发出来: 操作记录里另有一条说没发成; 建号那次不算失败, 但回答里没有码。
func TestAccountSetup_码没发出来(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	operator := f.operator(f.user("boss", model.StatusActive, managePerm), 0)
	f.svc.cfg.Kernel = failingSetup{f.svc.cfg.Kernel}
	user := f.user("one", model.StatusActive)
	if _, err := f.svc.IssueSetupCode(ctx, operator, user, true); localaccount.CodeOf(err) != localaccount.CodeLookupUnavailable {
		t.Errorf("得到 %v", err)
	}
	f.lastOperation(2, "user.setup_code", user, map[string]any{"issued": false, "revoked": true})

	created, err := f.svc.CreateAccount(ctx, operator, NewAccount{Username: "newbie"})
	if err != nil || created.Account.Username != "newbie" || created.SetupCode != nil {
		t.Errorf("账号建好了, 应说没有码: %+v %v", created, err)
	}
	f.lastOperation(5, "user.setup_code", created.Account.ID, map[string]any{"issued": false})
}

// 建号: 先查用户名 (两种账号、软删的都算); 建出来的没有口令、没有权限; 操作记录与账号同生共死, 在事务里再确认一次动手的人。
func TestCreateAccount(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	boss := f.user("boss", model.StatusActive, managePerm)
	operator := f.operator(boss, 0)
	f.thirdParty("google")
	f.exec("UPDATE users SET deleted_at = NOW() WHERE id = ?", f.user("gone", model.StatusActive))
	for _, name := range []string{"google", " GOOGLE ", "gone", "boss"} {
		if _, err := f.svc.CreateAccount(ctx, operator, NewAccount{Username: name}); localaccount.CodeOf(err) != localaccount.CodeUsernameTaken {
			t.Errorf("被占的 %q: 得到 %v", name, err)
		}
	}
	for name, input := range map[localaccount.Code]NewAccount{
		localaccount.CodeInvalidUsername: {Username: "a b"}, localaccount.CodeInvalidEmail: {Username: "newbie", Email: "nope"},
	} {
		if _, err := f.svc.CreateAccount(ctx, operator, input); localaccount.CodeOf(err) != name {
			t.Errorf("%+v: 得到 %v", input, err)
		}
	}
	if n := len(f.operations()); n != 0 {
		t.Fatalf("都没建成, 却有 %d 条操作记录", n)
	}

	created, err := f.svc.CreateAccount(ctx, operator, NewAccount{Username: "Newbie", Name: " 新人 ", Email: "newbie@example.test", EmailVerified: true})
	if err != nil || created.Account.Username != "newbie" || created.Account.Name != "新人" || created.SetupCode == nil || created.SetupCode.Username != "newbie" {
		t.Fatalf("建号: %+v %v", created, err)
	}
	ops := f.operations()
	if len(ops) != 2 || ops[0].Action != "user.create" || ops[0].TargetID != created.Account.ID.String() || ops[0].ActorID != boss || !strings.Contains(ops[0].AfterState, "newbie") || ops[1].Action != "user.setup_code" {
		t.Errorf("操作记录不对: %+v", ops)
	}
	user, err := f.svc.cfg.Users.GetByID(ctx, created.Account.ID)
	if err != nil || user.Kind != model.KindLocal || !user.CanSignIn() || user.HashOrEmpty() != "" || !user.EmailVerified || len(f.perms(user.ID)) != 0 {
		t.Errorf("建出来的账号不对: %+v %v", user, err)
	}
	if _, err := f.svc.CreateAccount(ctx, operator, NewAccount{Username: "other", Email: "NEWBIE@example.test"}); localaccount.CodeOf(err) != localaccount.CodeEmailTaken {
		t.Errorf("邮箱被占: 得到 %v", err)
	}

	// 权限刚被收走, 缓存里还有: 事务里的那一次确认挡得住, 账号与记录都不留下
	f.exec("DELETE FROM user_permissions WHERE user_id = ?", boss)
	if _, err := f.svc.CreateAccount(ctx, operator, NewAccount{Username: "late"}); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("刚被撤掉的管理员建号: 得到 %v", err)
	}
	if taken, _ := f.svc.cfg.Users.ExistsByUsername(ctx, "late"); taken || len(f.operations()) != 2 {
		t.Error("没有权限却留下了账号或记录")
	}
	if _, err := f.svc.IssueSetupCode(ctx, operator, created.Account.ID, false); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("刚被撤掉的管理员发码: 得到 %v", err)
	}
}
