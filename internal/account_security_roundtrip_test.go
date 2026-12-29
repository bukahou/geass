package internal

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	gatewayapi "github.com/bukahou/geass/gen/openapi"
	apiv2 "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/user/model"
)

// 账号与安全的完整往返: 登录过的设备、找回的链接、近期认证、我的登录方式、规则。装配见 local_account_harness_test.go。

// lockOut 有人从别处连错 10 次, 把这个账号锁住。
func (e *localEnv) lockOut(username string, from int) {
	e.t.Helper()
	for i := range 10 {
		e.device(from+i).login(username, "wrong password")
	}
	e.device(from+20).login(username, goodPassword).expect(e.t, "锁住之后没登录过的设备", http.StatusTooManyRequests, "throttled")
}

// ⭐ 账号被别人连着输错锁住时, 登录过的设备照样登得进、找得回; 没带凭据的、带着别的账号的、改过的都不行。
func TestDevice_别人锁住账号时登录过的设备照样登得进(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user, other := e.account("user"), e.account("other")
	home := e.device(1).mustLogin(user.Username, goodPassword)
	first := home.credentials
	if first == "" {
		t.Fatal("登录之后没有拿到设备凭据")
	}
	home.call(http.MethodPost, "/api/auth/logout", fields{"refreshToken": home.signedInTokens.refresh}).expect(t, "退出", http.StatusNoContent, "")
	if home.credentials != first {
		t.Error("退出登录时动了设备凭据")
	}
	home.login(user.Username, "wrong password").expect(t, "在登录过的设备上输错", http.StatusUnauthorized, "invalid_credentials")
	if home.credentials != first {
		t.Error("没登录上却换了设备凭据")
	}

	e.lockOut(user.Username, 10)
	home.mustLogin(user.Username, goodPassword).mustWork("锁着时在登录过的设备上")
	if home.credentials == first {
		t.Error("每次登录都应换成新的凭据")
	}
	for step, held := range map[string]string{
		"别的账号的": e.device(2).mustLogin(other.Username, goodPassword).credentials,
		"改过的":   first[:len(first)-2] + "xx",
		"太长的":   strings.Repeat("a", 5000),
	} {
		d := e.device(3)
		d.credentials = held
		d.login(user.Username, goodPassword).expect(t, "带着"+step, http.StatusTooManyRequests, "throttled")
	}

	// 一台设备上两个账号的凭据都留着
	both := e.device(4)
	both.credentials = home.credentials
	both.mustLogin(other.Username, goodPassword)
	both.login(user.Username, goodPassword).expect(t, "换了账号登录之后, 原来那个账号的还在", http.StatusOK, "")

	// 自己这台连着输错, 照样会锁
	for range 11 {
		home.login(user.Username, "wrong password")
	}
	home.login(user.Username, goodPassword).expect(t, "自己输错太多", http.StatusTooManyRequests, "throttled")
}

// 换了密码之后, 之前签的凭据一律不认; 换密码的这一台当场拿到新的 —— 改密之后它也要重新登录, 账号被别人锁着时照样登得进。改密与找回都是。
func TestDevice_换密码之后旧凭据作废(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	home, laptop := e.device(1).mustLogin(user.Username, goodPassword), e.device(2).mustLogin(user.Username, goodPassword)
	e.lockOut(user.Username, 10)
	// 账号锁着, 登录过的设备照样改得了密码、做得了近期认证
	home.reauth(goodPassword).expect(t, "锁着时再认证", http.StatusOK, "")
	waitPastSecond()
	old := home.credentials
	home.changePassword(home.passwordChangeCode(), "first new password").expect(t, "锁着时改密", http.StatusOK, "")
	if home.credentials == old || home.credentials == "" {
		t.Error("改密之后没有换成新的设备凭据: 这台会变成没登录过的")
	}
	e.inbox.next()                                      // 改密的通知
	e.lockOut2(user.Username, "first new password", 60) // 改好密码会解开账号的锁, 再锁一次
	laptop.login(user.Username, "first new password").expect(t, "改密之前登录过的另一台", http.StatusTooManyRequests, "throttled")
	home.mustLogin(user.Username, "first new password")

	// 找回: 在登录过的设备上申请、在它上面填码 (码记在它名下), 完成之后同样换成新的
	stale := home.credentials
	waitPastSecond()
	forgot(home, *user.Email).expect(t, "申请找回", http.StatusNoContent, "")
	code := e.inbox.next().code(t)
	elsewhere := e.device(3)
	reset(elsewhere, *user.Email, code, "second new password").expect(t, "在别的设备上填这个码", http.StatusBadRequest, "invalid_code")
	done := reset(home, *user.Email, code, "second new password")
	done.expect(t, "在申请的设备上填", http.StatusOK, "")
	home.passwordSet(done)
	home.mustWork("找回之后")
	if home.credentials == stale {
		t.Error("找回之后没有换成新的凭据")
	}
	e.lockOut2(user.Username, "second new password", 40)
	home.mustLogin(user.Username, "second new password")
	home.credentials = stale
	home.login(user.Username, "second new password").expect(t, "找回之前的凭据", http.StatusTooManyRequests, "throttled")
}

// waitPastSecond 等到「刚签的凭据早于接下来改的密码」: 凭据的签发时刻往上进到整秒, 改密的时刻往下取整到秒,
// 隔得不够远的分不出先后。
func waitPastSecond() {
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(2 * time.Second)))
}

// lockOut2 同 lockOut, 密码不是最初那个。
func (e *localEnv) lockOut2(username, password string, from int) {
	e.t.Helper()
	for i := range 10 {
		e.device(from+i).login(username, "wrong password")
	}
	e.device(from+20).login(username, password).expect(e.t, "锁住之后没登录过的设备", http.StatusTooManyRequests, "throttled")
}

// cookie 的样子: 线上带 __Host- 前缀与 Secure; 本机 http 开发时用另一个名字、不要 Secure。两种互不相认。
func TestDevice_cookie的样子(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	login := func(host, cookie string) *http.Response {
		t.Helper()
		body := strings.NewReader(fmt.Sprintf(`{"username":%q,"password":%q}`, user.Username, goodPassword))
		req, err := http.NewRequest(http.MethodPost, e.gatewayURL+"/api/auth/login", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("CF-Connecting-IP", e.device(1).address)
		req.Header.Set("Origin", webOrigin)
		req.Header.Set("Cookie", cookie)
		if host != "" {
			req.Host = host
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp
	}
	resp := login(publicHost, "")
	got := resp.Header.Values("Set-Cookie")
	if len(got) != 1 {
		t.Fatalf("应只种一个 cookie: %v", got)
	}
	name, rest, _ := strings.Cut(got[0], "=")
	value, attributes, _ := strings.Cut(rest, "; ")
	if name != deviceCookie || len(value) < 60 || attributes != "Path=/; Max-Age=15552000; HttpOnly; Secure; SameSite=Lax" {
		t.Errorf("线上的 cookie 不对: %s; %s", name, attributes)
	}
	// 浏览器跨子域带得上: 允许带凭据, 来源是写明的那一个
	if resp.Header.Get("Access-Control-Allow-Credentials") != "true" || resp.Header.Get("Access-Control-Allow-Origin") != webOrigin {
		t.Errorf("跨域不许带凭据: %v", resp.Header)
	}
	local := login("localhost:8080", "").Header.Get("Set-Cookie")
	if !strings.HasPrefix(local, "geass_device=") || strings.Contains(local, "Secure") || !strings.Contains(local, "HttpOnly; SameSite=Lax") {
		t.Errorf("本机的 cookie 不对: %s", local)
	}

	// 别的子域名盖得住不带前缀的名字, 所以线上不认它
	e.lockOut(user.Username, 10)
	plain, _, _ := strings.Cut(strings.TrimPrefix(local, "geass_device="), ";")
	if resp := login(publicHost, "geass_device="+plain); resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("线上认了不带前缀的 cookie: %d", resp.StatusCode)
	}
	if resp := login(publicHost, deviceCookie+"="+value); resp.StatusCode != http.StatusOK {
		t.Errorf("对照: 带前缀的应认得: %d", resp.StatusCode)
	}
}

// 没配根密钥、没配前端地址: 照常登录与找回, 只是没有设备凭据、信里没有链接。
func TestDevice_没配密钥与前端地址(t *testing.T) {
	e := newLocalEnv(t, socialOptions{bareConfig: true})
	user := e.account("user")
	d := e.device(1).mustLogin(user.Username, goodPassword)
	if d.credentials != "" {
		t.Error("没配密钥却发了凭据")
	}
	forgot(d, *user.Email).expect(t, "申请找回", http.StatusNoContent, "")
	letter := e.inbox.next()
	if strings.Contains(letter.Text+letter.HTML, "http") {
		t.Errorf("没配前端地址, 信里却有链接:\n%s", letter.Text)
	}
	reset(d, *user.Email, letter.code(t), "a brand new password").expect(t, "凭码找回", http.StatusOK, "")
	if !strings.Contains(e.logs.String(), `"event":"localaccount.devices_key_missing"`) {
		t.Error("没有留一条日志")
	}
}

// ⭐ 凭信里的链接找回: 打开它不消耗; 换一台设备也行; 用一次作废; 码与链接任用其一, 另一个跟着作废。
func TestRecovery_凭链接(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	old, d := e.device(1).mustLogin(user.Username, goodPassword), e.device(2)
	ask := func() receivedMail {
		t.Helper()
		// 发信有冷却, 用例里要连着申请几次
		e.db.Exec("DELETE FROM idp_local_counters WHERE LOWER(CONVERT(counter_key USING utf8mb4)) LIKE ? AND dimension LIKE 'send%'", "%"+e.tag+"%")
		forgot(d, *user.Email).expect(t, "申请找回", http.StatusNoContent, "")
		return e.inbox.next()
	}
	letter := ask()
	link := letter.link(t)
	// 邮箱的安全扫描会预先打开链接; 这一串在 # 后面, 服务器看不到, 也没有能用 GET 用掉它的地址
	for _, path := range []string{"/api/auth/reset-password?link=" + url.QueryEscape(link), "/api/auth/reset-password?token=" + url.QueryEscape(link)} {
		if a := d.call(http.MethodGet, path, nil); a.status < 400 {
			t.Errorf("GET %s 得到 %d", path, a.status)
		}
	}
	both := fields{"email": *user.Email, "code": letter.code(t), "link": link, "newPassword": "a brand new password"}
	d.call(http.MethodPost, "/api/auth/reset-password", both).expect(t, "两种都给", http.StatusBadRequest, "invalid_request")
	d.call(http.MethodPost, "/api/auth/reset-password", fields{"newPassword": "a brand new password"}).expect(t, "都不给", http.StatusBadRequest, "invalid_request")
	if out := resetByLink(d, strings.Repeat("A", 32), "a brand new password").expect(t, "链接不对", http.StatusBadRequest, "invalid_code"); !strings.Contains(out.Message, "链接") {
		t.Errorf("说法不对: %q", out.Message)
	}
	resetByLink(d, link, "password").expect(t, "太常见的密码不把链接用掉", http.StatusBadRequest, "password_rejected")

	done := resetByLink(d, link, "a brand new password")
	done.expect(t, "凭链接", http.StatusOK, "")
	if out := d.passwordSet(done); out.Session.User.Username != user.Username {
		t.Errorf("登录的是别人: %s", done.body)
	}
	d.mustWork("凭链接找回之后")
	old.mustBeOut("凭链接找回之后, 之前的设备")
	resetByLink(d, link, "yet another password").expect(t, "链接只能用一次", http.StatusBadRequest, "invalid_code")
	reset(e.device(3), *user.Email, letter.code(t), "yet another password").expect(t, "同一封信里的码", http.StatusBadRequest, "invalid_code")
	e.inbox.next() // 找回完成的通知

	// 反过来: 用了码, 链接作废; 之前每封信里的链接也都作废
	d = e.device(4)
	earlier, later := ask(), ask()
	reset(d, *user.Email, later.code(t), "third good password").expect(t, "凭码", http.StatusOK, "")
	for step, m := range map[string]receivedMail{"同一封信里的链接": later, "更早那封信里的链接": earlier} {
		resetByLink(e.device(5), m.link(t), "yet another password").expect(t, step, http.StatusBadRequest, "invalid_code")
	}
}

// ⭐ 改密再登录、改邮箱、找回之后, 另一个标签页恰好拿着旧令牌去续期 (含更早换下的那一把): 只是它自己被拒, 不连累新的登录。
func TestSession_另一个标签页拿旧令牌续期不连累新的(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	d := e.device(1).mustLogin(user.Username, goodPassword)
	stale := []string{d.signedInTokens.refresh}
	d.renew().expect(t, "续期", http.StatusOK, "")
	stale = append(stale, d.signedInTokens.refresh)

	late := func(step string) {
		t.Helper()
		for i, token := range stale {
			tab := &device{e: e, address: d.address, signedInTokens: signedInTokens{refresh: token}}
			if a := tab.renew(); a.status != http.StatusUnauthorized {
				t.Errorf("%s: 旧令牌 %d 续期得到 %d", step, i, a.status)
			}
		}
		if n := len(e.logged("session.replay_detected")); n != 0 {
			t.Errorf("%s: 被当成了重放", step)
		}
		d.mustWork(step)
		stale = append(stale, d.signedInTokens.refresh)
	}
	d.changePassword(d.passwordChangeCode(), "first new password").expect(t, "改密", http.StatusOK, "")
	d.mustLogin(user.Username, "first new password")
	late("改密再登录之后")
	e.inbox.next()

	d.startEmailChange(e.email("next")).expect(t, "改邮箱", http.StatusNoContent, "")
	done := d.call(http.MethodPost, "/api/v2/me/email/confirm", fields{"code": e.inbox.next().code(t)})
	done.expect(t, "确认", http.StatusOK, "")
	var changed apiv2.EmailChangeResult
	done.into(t, &changed)
	d.signedInTokens = signedInTokens{changed.Session.AccessToken, changed.Session.RefreshToken}
	late("改邮箱之后")

	e.inbox.next()
	forgot(d, e.email("next")).expect(t, "申请找回", http.StatusNoContent, "")
	done = resetByLink(d, e.inbox.next().link(t), "second new password")
	done.expect(t, "找回", http.StatusOK, "")
	d.passwordSet(done)
	late("找回之后")
}

// 近期认证: 输错是 403、不算登录失败、计进锁定; 输对之后改邮箱走得通。
func TestReauth_输错与输对(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	d := e.device(1).mustLogin(user.Username, goodPassword)
	if out := d.reauth("wrong password").expect(t, "输错", http.StatusForbidden, "invalid_credentials"); out.Message != "密码不对" {
		t.Errorf("说法不对: %q", out.Message)
	}
	d.mustWork("输错之后")
	a := d.reauth(goodPassword)
	a.expect(t, "输对", http.StatusOK, "")
	if strings.Contains(string(a.body), "oken") || a.header.Get("Set-Cookie") != "" {
		t.Errorf("近期认证不该给令牌, 也不发新的设备凭据: %s", a.body)
	}
	d.reauth("").expect(t, "空的", http.StatusBadRequest, "")
	d.reauth(strings.Repeat("a", 513)).expect(t, "太长的", http.StatusBadRequest, "")

	// 没有设备凭据的 (App、换掉的浏览器) 计在账号上: 输错太多次, 登录也锁住
	bare := &device{e: e, address: d.address, signedInTokens: d.signedInTokens}
	for range 10 {
		bare.reauth("wrong password").expect(t, "连着输错", http.StatusForbidden, "invalid_credentials")
	}
	bare.reauth(goodPassword).expect(t, "输错太多次", http.StatusTooManyRequests, "throttled")
	e.device(2).login(user.Username, goodPassword).expect(t, "登录也锁住", http.StatusTooManyRequests, "throttled")
	d.reauth(goodPassword).expect(t, "带着凭据的不受影响", http.StatusOK, "")
	e.drain()
	if n := e.count("SELECT COUNT(*) FROM user_logins WHERE user_id = ? AND login_status = ? AND failure_reason = '密码错误'", user.ID, model.LoginStatusFailed); n != 0 {
		t.Errorf("近期认证输错被记成了 %d 次登录失败", n)
	}

	// 这台设备在别处被退出了: 手里的访问令牌还没到期, 但登录真的不在了 —— 这时才是 401
	if err := e.db.Exec("UPDATE user_sessions SET is_valid = 0 WHERE user_id = ?", user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if a := d.reauth(goodPassword); a.status != http.StatusUnauthorized {
		t.Errorf("登录已经不在: 得到 %d %s", a.status, a.body)
	}
}

func (d *device) mySignIn() apiv2.MySignIn {
	d.e.t.Helper()
	a := d.call(http.MethodGet, "/api/v2/me/sign-in", nil)
	a.expect(d.e.t, "我的登录方式", http.StatusOK, "")
	var out apiv2.MySignIn
	a.into(d.e.t, &out)
	return out
}

// authType 「我是谁」里说的: 这是哪一种账号。
func (d *device) authType() apiv2.AuthType {
	d.e.t.Helper()
	a := d.call(http.MethodGet, "/api/v2/me/profile", nil)
	a.expect(d.e.t, "我是谁", http.StatusOK, "")
	var out apiv2.AuthUser
	a.into(d.e.t, &out)
	if out.AuthType == nil {
		return ""
	}
	return *out.AuthType
}

// 我用什么登录、能改哪几项; 第三方账号来改密、改邮箱、近期认证都是 403。
func TestMySignIn_两种账号(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	d := e.device(1).mustLogin(user.Username, goodPassword)
	got := d.mySignIn()
	if d.authType() != apiv2.AuthTypePassword || got.Email == nil || *got.Email != *user.Email || got.EmailVerified == nil || !*got.EmailVerified || !got.CanChangePassword ||
		!got.CanChangeEmail || got.ReauthMethod != apiv2.ReauthMethodPassword || !got.ReauthValid || got.ReauthValidUntil == nil || got.ReauthWindowSeconds != 600 {
		t.Errorf("本站账号: %+v", got)
	}
	if err := e.db.Exec("UPDATE user_sessions SET authenticated_at = NOW() - INTERVAL 11 MINUTE WHERE user_id = ?", user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got := d.mySignIn(); got.ReauthValid || got.ReauthValidUntil != nil {
		t.Errorf("登录太久: %+v", got)
	}

	who := e.person("google")
	landing := e.browser().signIn(who, "")
	fragment, err := url.ParseQuery(landing.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	third := &device{e: e, address: e.device(2).address, signedInTokens: signedInTokens{fragment.Get("access_token"), fragment.Get("refresh_token")}}
	got = third.mySignIn()
	if third.authType() != apiv2.AuthTypeFederated || got.Email != nil || got.EmailVerified != nil || got.CanChangePassword || got.CanChangeEmail || got.ReauthMethod != apiv2.ReauthMethodThirdParty || !got.ReauthValid {
		t.Errorf("第三方账号: %+v", got)
	}
	third.reauth(goodPassword).expect(t, "近期认证", http.StatusForbidden, "method_not_allowed")
	third.startPasswordChange().expect(t, "改密发码", http.StatusForbidden, "method_not_allowed")
	third.changePassword("123456", "another good password").expect(t, "改密", http.StatusForbidden, "method_not_allowed")
	third.startEmailChange(e.email("x")).expect(t, "改邮箱", http.StatusForbidden, "method_not_allowed")
	third.call(http.MethodPost, "/api/v2/me/email/confirm", fields{"code": "123456"}).expect(t, "确认邮箱", http.StatusForbidden, "method_not_allowed")
	third.mustWork("都被拒绝之后")
}

// 规则不用登录就能取; 验证码几位, 与信里真的发出去的一样。
func TestAccountRules_不用登录(t *testing.T) {
	rulesOf := func(e *localEnv) gatewayapi.AccountRules {
		t.Helper()
		a := e.device(1).call(http.MethodGet, "/api/auth/options", nil)
		a.expect(t, "取规则", http.StatusOK, "")
		var out gatewayapi.AccountRules
		a.into(t, &out)
		return out
	}
	open := newLocalEnv(t, socialOptions{})
	want := gatewayapi.AccountRules{
		RegistrationOpen: true, Username: gatewayapi.UsernameRules{MinLength: 3, MaxLength: 32, Pattern: `^[A-Za-z0-9_.-]+$`},
		Password: gatewayapi.PasswordRules{MinLength: 8, MaxLength: 128}, Code: gatewayapi.CodeRules{Length: 6, TtlSeconds: 600},
	}
	if got := rulesOf(open); got != want {
		t.Errorf("得到 %+v", got)
	}
	sendCode(open.device(2), open.name("a"), open.email("a")).expect(t, "发码", http.StatusNoContent, "")
	if code := open.inbox.next().code(t); strconv.Itoa(len(code)) != "6" {
		t.Errorf("信里的码是 %d 位", len(code))
	}
	if got := rulesOf(newLocalEnv(t, socialOptions{admission: "none"})); got.RegistrationOpen {
		t.Error("不开放注册时说成了开放")
	}
}

// 太长的字段在网关就拒绝, 说清是哪一项, 不带内容。
func TestLimits_太长的当场拒绝(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	long := strings.Repeat("密", 600)
	for path, in := range map[string]fields{
		"/api/auth/login":              {"username": "a", "password": long},
		"/api/auth/register":           {"username": "abc", "email": "a@example.test", "code": "123456", "password": goodPassword, "nickname": long},
		"/api/auth/register/send-code": {"username": long, "email": "a@example.test"},
		"/api/auth/forgot-password":    {"email": long},
		"/api/auth/reset-password":     {"link": long, "newPassword": goodPassword},
		"/api/auth/setup-password":     {"username": "abc", "code": long, "newPassword": goodPassword},
	} {
		if out := e.device(1).call(http.MethodPost, path, in).expect(t, path, http.StatusBadRequest, "invalid_request"); strings.Contains(out.Message, "密密") || !strings.Contains(out.Message, "太长") {
			t.Errorf("%s: 说法不对: %q", path, out.Message)
		}
	}
	e.device(1).call(http.MethodPost, "/api/auth/setup-password", fields{"username": "abc", "code": "AAAA", "newPassword": goodPassword}).
		expect(t, "没有这个人的设定码", http.StatusBadRequest, "invalid_code")
}
