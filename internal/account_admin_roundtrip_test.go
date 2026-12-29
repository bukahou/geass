package internal

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	apiv2 "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/user/model"
)

// 后台建号与发设定码 → 本人凭设定码设密码 → 登录。都经网关, 请求按契约校验。

func (d *device) createAccount(in map[string]any) answer {
	return d.call(http.MethodPost, "/api/v2/admin/accounts", in)
}

func (d *device) issueSetupCode(target model.User, suspected bool) answer {
	return d.call(http.MethodPost, "/api/v2/admin/accounts/"+target.ID.String()+"/setup-code", map[string]any{"suspectedCompromise": suspected})
}

// setupCodeOf 发码的回答; 必须不许缓存。
func (a answer) setupCodeOf(t *testing.T) apiv2.AdminIssuedSetupCode {
	t.Helper()
	a.expect(t, "发设定码", http.StatusOK, "")
	if a.header.Get("Cache-Control") != "no-store" {
		t.Errorf("带着设定码的回答 Cache-Control 是 %q", a.header.Get("Cache-Control"))
	}
	var out apiv2.AdminIssuedSetupCode
	a.into(t, &out)
	return out
}

func setupPassword(d *device, username, code, password string) answer {
	return d.call(http.MethodPost, "/api/auth/setup-password", fields{"username": username, "code": code, "newPassword": password})
}

// ⭐ 管理员建号 → 把登录名与设定码转交 → 本人设密码, 直接登录好 → 之后用密码登录。
func TestAdmin_建号到登录(t *testing.T) {
	e := newLocalEnv(t, socialOptions{admission: "none"}) // 不开放自助注册时, 管理员照样能建
	boss, d := e.admin(), e.device(1)
	name, email := e.name("Newbie"), e.email("newbie")
	a := boss.createAccount(map[string]any{"username": name, "name": "新人", "email": email, "emailVerified": true})
	a.expect(t, "建号", http.StatusCreated, "")
	var created apiv2.AdminCreatedAccount
	a.into(t, &created)
	if a.header.Get("Cache-Control") != "no-store" || created.SetupCode == nil || created.SetupCode.Username != strings.ToLower(name) || created.Account.Name != "新人" {
		t.Fatalf("建号的回答不对: %v %s", a.header, a.body)
	}
	code := created.SetupCode.Code

	// 还没设密码: 登不进, 找回也不发信
	d.login(name, "").expect(t, "空密码", http.StatusUnauthorized, "invalid_credentials")
	forgot(d, email).expect(t, "没有密码的账号申请找回", http.StatusNoContent, "")
	e.inbox.empty(e.drain)

	setupPassword(d, name, "AAAABBBBCCCCDDDDEEEEFFFFGG", goodPassword).expect(t, "码不对", http.StatusBadRequest, "invalid_code")
	setupPassword(d, name, code, "short").expect(t, "太短的不把码用掉", http.StatusBadRequest, "password_rejected")
	// 转抄时分了组、改了大小写也认
	spaced := strings.ToLower(code[:13] + "-" + code[13:20] + " " + code[20:])
	done := setupPassword(d, name, spaced, goodPassword)
	done.expect(t, "设密码", http.StatusOK, "")
	if out := d.passwordSet(done); out.Session.User.Id != created.Account.Id || d.credentials == "" {
		t.Errorf("登录的不是这个账号, 或没有设备凭据: %s", done.body)
	}
	d.mustWork("设密码之后")
	e.inbox.next() // 设了密码的通知
	setupPassword(e.device(2), name, code, "another good password").expect(t, "码只能用一次", http.StatusBadRequest, "invalid_code")
	e.device(2).mustLogin(email, goodPassword).mustWork("用确认过的邮箱登录")

	boss.createAccount(map[string]any{"username": name, "emailVerified": false}).expect(t, "用户名被占", http.StatusConflict, "username_taken")
	boss.createAccount(map[string]any{"username": e.name("x"), "email": email, "emailVerified": true}).expect(t, "邮箱被占", http.StatusConflict, "email_taken")
	boss.createAccount(map[string]any{"username": "a b", "emailVerified": false}).expect(t, "用户名不合规矩", http.StatusBadRequest, "invalid_username")
	boss.createAccount(map[string]any{"username": e.name("x")}).expect(t, "没说邮箱确认过没有", http.StatusBadRequest, "")
	d.createAccount(map[string]any{"username": e.name("x"), "emailVerified": false}).expect(t, "不是管理员", http.StatusForbidden, "")
}

// ⭐ 管理员填了邮箱、没确认属于本人: 「账号与安全」要说清还没验证, 这时不能用它登录与找回; 本人往同一个地址收一次码就都能用了。
func TestAdmin_没确认过的邮箱本人来验证(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss, d := e.admin(), e.device(1)
	name, email := e.name("quiet"), e.email("quiet")
	a := boss.createAccount(map[string]any{"username": name, "email": email, "emailVerified": false})
	a.expect(t, "建号", http.StatusCreated, "")
	var created apiv2.AdminCreatedAccount
	a.into(t, &created)
	done := setupPassword(d, name, created.SetupCode.Code, goodPassword)
	done.expect(t, "设密码", http.StatusOK, "")
	d.passwordSet(done)

	check := func(step string, verified bool) {
		t.Helper()
		if got := d.mySignIn(); got.Email == nil || *got.Email != email || got.EmailVerified == nil || *got.EmailVerified != verified {
			t.Errorf("%s: 我的登录方式里的邮箱不对: %s", step, d.call(http.MethodGet, "/api/v2/me/sign-in", nil).body)
		}
		e.drain()
		mails := e.inbox.count()
		forgot(e.device(3), email).expect(t, step+": 申请找回", http.StatusNoContent, "")
		e.drain()
		if sent := e.inbox.count() - mails; (sent == 1) != verified {
			t.Errorf("%s: 找回寄了 %d 封", step, sent)
		}
		if status := e.device(4).login(email, goodPassword).status; (status == http.StatusOK) != verified {
			t.Errorf("%s: 用邮箱登录得到 %d", step, status)
		}
	}
	check("验证之前", false)
	waitPastSecond()
	d.startEmailChange(email).expect(t, "往原来的地址发码", http.StatusNoContent, "")
	d.call(http.MethodPost, "/api/v2/me/email/confirm", fields{"code": e.inbox.next().code(t)}).expect(t, "验证", http.StatusOK, "")
	d.mustLogin(name, goodPassword)
	e.db.Exec("DELETE FROM idp_local_counters WHERE counter_key = ?", "send:recover_password:"+email) // 同一个地址 60 秒里只能申请一次
	check("验证之后", true)
}

// ageSessions 让这次测试里登录着的都变成 11 分钟前认证的。
func (e *localEnv) ageSessions() {
	e.t.Helper()
	if err := e.db.Exec("UPDATE user_sessions SET authenticated_at = NOW() - INTERVAL 11 MINUTE WHERE user_id IN (SELECT id FROM users WHERE username LIKE ?)", e.tag+"%").Error; err != nil {
		e.t.Fatal(err)
	}
}

// 动手的人最近没认证过: 403, 说清该怎么再认证; 照着做完就能发。密码登录的输密码, Google 登录的再走一次 Google。
func TestAdmin_发设定码要近期认证(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss, user := e.admin(), e.account("user")
	refused := func(a answer, method apiv2.ReauthMethod) {
		t.Helper()
		if out := a.expect(t, "太久没认证", http.StatusForbidden, "reauth_required"); out.ReauthMethod == nil || *out.ReauthMethod != string(method) {
			t.Errorf("没有说清该怎么再认证: %+v", out)
		}
	}
	e.ageSessions()
	refused(boss.issueSetupCode(user, false), apiv2.ReauthMethodPassword)
	refused(boss.createAccount(map[string]any{"username": e.name("x"), "emailVerified": false}), apiv2.ReauthMethodPassword)
	boss.reauth("wrong password").expect(t, "输错", http.StatusForbidden, "invalid_credentials")
	refused(boss.issueSetupCode(user, false), apiv2.ReauthMethodPassword)
	boss.reauth(goodPassword).expect(t, "再认证", http.StatusOK, "")
	boss.issueSetupCode(user, false).setupCodeOf(t)

	who := e.person("boss")
	signIn := func() *device {
		t.Helper()
		fragment, err := url.ParseQuery(e.browser().signIn(who, "").Fragment)
		if err != nil {
			t.Fatal(err)
		}
		return &device{e: e, address: e.device(5).address, signedInTokens: signedInTokens{fragment.Get("access_token"), fragment.Get("refresh_token")}}
	}
	google := signIn()
	if err := e.db.Exec("INSERT INTO user_permissions (user_id, permission, granted_at) SELECT user_id, 'user:manage', NOW() FROM identities WHERE subject = ?", who.Key).Error; err != nil {
		t.Fatal(err)
	}
	google.issueSetupCode(user, false).setupCodeOf(t)
	e.ageSessions()
	refused(google.issueSetupCode(user, false), apiv2.ReauthMethodThirdParty)
	google = signIn()
	google.issueSetupCode(user, false).setupCodeOf(t)
}

// 给别人「管理员」(「全部权限」里也有它) 之前要近期认证; 给「私密内容」、收回权限、封禁都照旧。
func TestAdmin_给管理员要近期认证(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss, user := e.admin(), e.account("user")
	permission := func(method, value string) answer {
		return boss.call(method, "/api/v2/admin/users/"+user.ID.String()+"/permissions/"+url.PathEscape(value), nil)
	}
	held := func() (out []string) {
		t.Helper()
		if err := e.db.Raw("SELECT permission FROM user_permissions WHERE user_id = ? ORDER BY permission", user.ID).Scan(&out).Error; err != nil {
			t.Fatal(err)
		}
		return out
	}
	e.ageSessions()
	for _, value := range []string{"user:manage", "*"} {
		out := permission(http.MethodPut, value).expect(t, "太久没认证时给 "+value, http.StatusForbidden, "reauth_required")
		// iOS 没有再认证的小窗, 只会显示这一句
		if out.ReauthMethod == nil || *out.ReauthMethod != string(apiv2.ReauthMethodPassword) || !strings.Contains(out.Message, "重新登录") {
			t.Errorf("没有说清该怎么办: %+v", out)
		}
	}
	permission(http.MethodPut, "content:adult").expect(t, "给私密内容", http.StatusNoContent, "")
	if got := held(); !slices.Equal(got, []string{"content:adult"}) {
		t.Fatalf("现在应只有私密内容, 得到 %v", got)
	}
	permission(http.MethodDelete, "content:adult").expect(t, "收回私密内容", http.StatusNoContent, "")

	boss.reauth(goodPassword).expect(t, "再认证", http.StatusOK, "")
	permission(http.MethodPut, "user:manage").expect(t, "认证之后给管理员", http.StatusNoContent, "")
	if got := held(); !slices.Equal(got, []string{"user:manage"}) {
		t.Fatalf("现在应是管理员, 得到 %v", got)
	}
	e.ageSessions()
	permission(http.MethodDelete, "user:manage").expect(t, "收回管理员不用认证", http.StatusNoContent, "")
	boss.call(http.MethodPut, "/api/v2/admin/users/"+user.ID.String()+"/status", map[string]any{"status": "banned"}).expect(t, "封禁不用认证", http.StatusNoContent, "")
	if len(held()) != 0 {
		t.Error("没有收回")
	}
}

// 谁不能被重置, 对外的错误码与封禁相同; 第三方账号 403。
func TestAdmin_谁不能被重置(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss := e.admin()
	grant := func(u model.User, permission string) model.User {
		t.Helper()
		if err := e.db.Exec("INSERT INTO user_permissions (user_id, permission, granted_at) VALUES (?, ?, NOW())", u.ID, permission).Error; err != nil {
			t.Fatal(err)
		}
		return u
	}
	for want, target := range map[string]model.User{
		"account_protected_self":     e.userByName(e.name("boss")),
		"account_protected_wildcard": grant(e.account("root"), "*"),
		"account_protected_manager":  grant(e.account("peer"), "user:manage"),
	} {
		if out := boss.issueSetupCode(target, true).expect(t, want, http.StatusPreconditionFailed, ""); out.Code != want {
			t.Errorf("%s: 得到 %+v", want, out)
		}
	}
	third := e.account("third", func(u *model.User) { u.Kind, u.PasswordHash = model.KindThirdParty, nil })
	boss.issueSetupCode(third, false).expect(t, "第三方账号", http.StatusForbidden, "method_not_allowed")
	boss.call(http.MethodPost, "/api/v2/admin/accounts/"+third.ID.String()+"/setup-code", map[string]any{}).expect(t, "没说是不是怀疑被盗", http.StatusBadRequest, "")
	gone := third
	gone.ID[15]++
	boss.issueSetupCode(gone, false).expect(t, "没有这个账号", http.StatusNotFound, "user_not_found")
}

// ⭐ 重置: 平常的, 旧密码与设备在码被用掉之前照旧; 怀疑被盗的, 旧密码立刻不能用、已有的登录全部失效, 只有收到码的本人进得来。
func TestAdmin_重置(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss, user := e.admin(), e.account("user")
	thief := e.device(1).mustLogin(user.Username, goodPassword)

	ordinary := boss.issueSetupCode(user, false).setupCodeOf(t)
	if ordinary.Revoked != nil {
		t.Errorf("没选怀疑被盗: %+v", ordinary.Revoked)
	}
	if notice := e.inbox.next(); notice.To != *user.Email || strings.Contains(notice.Text, ordinary.SetupCode.Code) {
		t.Errorf("要通知本人, 而且信里不能有码: %+v", notice)
	}
	thief.mustWork("平常的重置之后")
	e.device(2).mustLogin(user.Username, goodPassword)

	urgent := boss.issueSetupCode(user, true).setupCodeOf(t)
	e.inbox.next()
	if urgent.Revoked == nil || urgent.Revoked.Revoked != 2 || !urgent.Revoked.AtOnce {
		t.Errorf("怀疑被盗: %+v", urgent.Revoked)
	}
	thief.mustBeOut("怀疑被盗之后")
	thief.login(user.Username, goodPassword).expect(t, "旧密码 (带着登录过的设备的凭据)", http.StatusUnauthorized, "invalid_credentials")
	forgot(thief, *user.Email).expect(t, "密码被去掉之后申请找回", http.StatusNoContent, "")
	e.inbox.empty(e.drain) // 找回不能给没有密码的账号添上一个
	setupPassword(e.device(3), user.Username, ordinary.SetupCode.Code, "a brand new password").expect(t, "之前那个码", http.StatusBadRequest, "invalid_code")
	d := e.device(3)
	done := setupPassword(d, urgent.SetupCode.Username, urgent.SetupCode.Code, "a brand new password")
	done.expect(t, "本人设新密码", http.StatusOK, "")
	d.passwordSet(done)
	d.mustWork("重置之后")
	e.inbox.next()
}

// ⭐ 设定码不进日志、追踪与操作记录 (带对照); 操作记录写着谁、对谁。
func TestAdmin_设定码不留痕(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss, user := e.admin(), e.account("user")
	secrets := []string{boss.issueSetupCode(user, false).setupCodeOf(t).SetupCode.Code, boss.issueSetupCode(user, true).setupCodeOf(t).SetupCode.Code}
	a := boss.createAccount(map[string]any{"username": e.name("newbie"), "emailVerified": false})
	a.expect(t, "建号", http.StatusCreated, "")
	var created apiv2.AdminCreatedAccount
	a.into(t, &created)
	secrets = append(secrets, created.SetupCode.Code)
	setupPassword(e.device(1), user.Username, secrets[1], goodPassword).expect(t, "设密码", http.StatusOK, "")
	setupPassword(e.device(2), user.Username, secrets[0], goodPassword).expect(t, "作废的码", http.StatusBadRequest, "invalid_code")
	e.drain()

	var operations []struct{ Action, TargetID, BeforeState, AfterState string }
	if err := e.db.Raw("SELECT action, target_id, before_state, after_state FROM admin_operations WHERE actor_id = ? ORDER BY id", e.userByName(e.name("boss")).ID).Scan(&operations).Error; err != nil {
		t.Fatal(err)
	}
	var actions, states []string
	for _, op := range operations {
		actions, states = append(actions, op.Action), append(states, op.TargetID+op.BeforeState+op.AfterState)
	}
	if got := strings.Join(actions, " "); got != "user.setup_code user.setup_code user.create user.setup_code" {
		t.Errorf("操作记录不对: %s", got)
	}
	logs, traces, recorded := e.logs.String(), e.spansText(), strings.Join(states, "\n")
	for i, secret := range secrets {
		for place, text := range map[string]string{"日志": logs, "追踪": traces, "操作记录": recorded} {
			if len(secret) != 26 || strings.Contains(strings.ToUpper(text), secret) {
				t.Errorf("第 %d 个设定码 (%d 位) 进了%s", i, len(secret), place)
			}
		}
	}
	for place, found := range map[string]bool{
		"日志": strings.Contains(logs, `"event":"setup_code.issued"`) && strings.Contains(logs, `"event":"account.created_by_admin"`) && strings.Contains(logs, "/setup-code"),
		"追踪": strings.Contains(traces, "/setup-code"), "操作记录": strings.Contains(recorded, user.ID.String()),
	} {
		if !found {
			t.Errorf("对照失效: %s里没有这几次操作", place)
		}
	}
}
