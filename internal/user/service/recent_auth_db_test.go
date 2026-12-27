package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// movableClock 能往后拨的钟: 内核与近期认证都看它。
type movableClock struct{ at time.Time }

func (c *movableClock) now() time.Time { return c.at }

func newClockedFixture(t *testing.T) (*localFixture, *movableClock) {
	clock := &movableClock{at: time.Now().Truncate(time.Second)}
	return newLocalFixtureWith(t, nil, newTestTokens(t, stubAuthClient{}, nil), clock.now), clock
}

// signIn 登录, 返回这条会话的编号。
func (f *localFixture) signIn(u *model.User) string {
	f.t.Helper()
	if _, err := f.auth.Login(context.Background(), LoginInput{Identifier: u.Username, Password: knownPassword}); err != nil {
		f.t.Fatal(err)
	}
	var id string
	if err := f.db.Raw("SELECT id FROM user_sessions WHERE user_id = ? ORDER BY id DESC LIMIT 1", u.ID).Scan(&id).Error; err != nil || id == "" {
		f.t.Fatalf("没有会话: %v", err)
	}
	return id
}

// ⭐ 10 分钟的窗口: 刚登录算认证过; 过了要再输一次密码; 再过 10 分钟又要。改邮箱 (内核判)、「我的登录方式」与后台要的那一道
// (自己判) 三处同时翻过去, 判的是同一个窗口。
func TestReauthenticate_十分钟之后又要再认证(t *testing.T) {
	f, clock := newClockedFixture(t)
	ctx, u := context.Background(), f.account("owner", nil)
	session, start := f.signIn(u), clock.at

	sent := 0
	check := func(step string, fresh bool) {
		t.Helper()
		sent++
		err := f.svc.RequestEmailChange(ctx, u.ID, session, f.tag+string(rune('a'+sent))+"@example.test")
		if required := localaccount.CodeOf(err) == localaccount.CodeReauthRequired; required == fresh || (fresh && err != nil) {
			t.Errorf("%s: 改邮箱得到 %v", step, err)
		}
		if info, err := f.svc.GetSignIn(ctx, u.ID, session); err != nil || info.ReauthValidUntil.IsZero() == fresh {
			t.Errorf("%s: 我的登录方式说有效期到 %v, %v", step, info.ReauthValidUntil, err)
		}
		if err := f.recent.Require(ctx, u.ID, session, model.KindLocal); (err == nil) != fresh {
			t.Errorf("%s: 后台那一道得到 %v", step, err)
		}
	}
	check("刚登录", true)
	clock.at = start.Add(10 * time.Minute)
	check("正好 10 分钟", true)
	clock.at = start.Add(10*time.Minute + time.Second)
	check("过了 10 分钟", false)

	reauth := func(password string) (time.Time, error) {
		return f.svc.Reauthenticate(ctx, ReauthInput{UserID: u.ID, SessionID: session, Password: password})
	}
	if _, err := reauth("not my password"); localaccount.CodeOf(err) != localaccount.CodeInvalidCredentials {
		t.Errorf("密码不对: %v", err)
	}
	check("输错之后", false)
	until, err := reauth(knownPassword)
	if err != nil || !until.Equal(clock.at.Add(10*time.Minute)) {
		t.Fatalf("再认证: 有效到 %v, %v", until, err)
	}
	check("再认证之后", true)
	clock.at = clock.at.Add(10*time.Minute + time.Second)
	check("又过了 10 分钟", false)
}

// ⭐ 登录还新时也真的核对: 刚登录就故意填错, 必须失败。
func TestReauthenticate_刚登录也要真的核对(t *testing.T) {
	f, ctx := newLocalFixture(t), context.Background()
	u := f.account("owner", nil)
	session := f.signIn(u)
	if _, err := f.svc.Reauthenticate(ctx, ReauthInput{UserID: u.ID, SessionID: session, Password: "not my password"}); localaccount.CodeOf(err) != localaccount.CodeInvalidCredentials {
		t.Fatalf("填错口令也成功了: %v", err)
	}
	// 口令对了, 而这条会话已经不在: 说登录失效, 不能写到别人的会话上
	other := f.signIn(f.account("other", nil))
	for step, id := range map[string]string{"没有编号": "", "别人的会话": other, "编号不对": "0"} {
		if _, err := f.svc.Reauthenticate(ctx, ReauthInput{UserID: u.ID, SessionID: id, Password: knownPassword}); !errors.Is(err, ErrNoCurrentSession) {
			t.Errorf("%s: 得到 %v", step, err)
		}
	}
}

// 第三方账号: 改密、改邮箱、近期认证都说不能这样做; 不知道什么时候认证的会话 (换版之前的) 按要再认证算。
func TestGetSignIn(t *testing.T) {
	f, ctx := newLocalFixture(t), context.Background()
	third := f.account("third", func(u *model.User) {
		u.Kind, u.PasswordHash, u.Email, u.EmailVerified, u.UpstreamEmail = model.KindThirdParty, nil, nil, false, f.tag+"@gmail.example"
	})
	if err := f.db.Create(&model.Identity{UserID: third.ID, Provider: "google", Subject: f.tag}).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Exec("DELETE FROM identities WHERE subject = ?", f.tag) })
	info, err := f.svc.GetSignIn(ctx, third.ID, "")
	want := SignInInfo{ReauthMethod: ReauthThirdParty, ReauthWindow: 10 * time.Minute}
	if err != nil || info != want {
		t.Errorf("第三方账号: %+v %v", info, err)
	}
	for step, err := range map[string]error{
		"改密发码": f.svc.RequestPasswordChange(ctx, third.ID, ""),
		"改密":   second(f.svc.ChangePassword(ctx, PasswordChangeInput{UserID: third.ID, New: knownPassword})),
		"改邮箱":  f.svc.RequestEmailChange(ctx, third.ID, "", "a@example.test"),
		"确认邮箱": second(f.svc.ConfirmEmailChange(ctx, third.ID, "", "123456")),
		"近期认证": second(f.svc.Reauthenticate(ctx, ReauthInput{UserID: third.ID, Password: knownPassword})),
	} {
		if localaccount.CodeOf(err) != localaccount.CodeMethodNotAllowed {
			t.Errorf("第三方账号%s: 得到 %v", step, err)
		}
	}

	local := f.account("local", nil)
	session := f.signIn(local)
	info, err = f.svc.GetSignIn(ctx, local.ID, session)
	if err != nil || info.Email != *local.Email || !info.EmailVerified || !info.CanChangePassword || !info.CanChangeEmail ||
		info.ReauthMethod != ReauthPassword || info.ReauthValidUntil.Before(time.Now()) {
		t.Errorf("本站账号: %+v %v", info, err)
	}
	if err := f.db.Exec("UPDATE user_sessions SET authenticated_at = NULL WHERE id = ?", session).Error; err != nil {
		t.Fatal(err)
	}
	if info, err = f.svc.GetSignIn(ctx, local.ID, session); err != nil || !info.ReauthValidUntil.IsZero() {
		t.Errorf("不知道什么时候认证的会话: %+v %v", info, err)
	}
	unset := f.account("unset", func(u *model.User) { u.PasswordHash = nil })
	if info, err = f.svc.GetSignIn(ctx, unset.ID, ""); err != nil || info.CanChangePassword || info.CanChangeEmail {
		t.Errorf("还没设过口令的: %+v %v", info, err)
	}
	// 验证码只往验证过的邮箱寄: 没有的改不了密码, 但能去加 (验证) 一个
	for name, change := range map[string]func(*model.User){"unverified": func(u *model.User) { u.EmailVerified = false }, "nomail": func(u *model.User) { u.Email, u.EmailVerified = nil, false }} {
		u := f.account(name, change)
		if info, err = f.svc.GetSignIn(ctx, u.ID, ""); err != nil || info.CanChangePassword || !info.CanChangeEmail {
			t.Errorf("%s: %+v %v", name, info, err)
		}
		if err := f.svc.RequestPasswordChange(ctx, u.ID, ""); localaccount.CodeOf(err) != localaccount.CodeMethodNotAllowed {
			t.Errorf("%s 发码: %v", name, err)
		}
		if _, err := f.svc.ChangePassword(ctx, PasswordChangeInput{UserID: u.ID, Code: "123456", New: "another good password"}); localaccount.CodeOf(err) != localaccount.CodeMethodNotAllowed {
			t.Errorf("%s 改密: %v", name, err)
		}
	}
	if _, err = f.svc.GetSignIn(ctx, binuuid.MustNew(), ""); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("没有这个人: %v", err)
	}
}

func second[T any](_ T, err error) error { return err }
