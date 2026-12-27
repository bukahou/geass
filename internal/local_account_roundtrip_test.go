package internal

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	gatewayapi "github.com/bukahou/geass/gen/openapi"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/model"
)

func sendCode(d *device, username, email string) answer {
	return d.call(http.MethodPost, "/api/auth/register/send-code", fields{"username": username, "email": email})
}

func register(d *device, username, email, code, password string) answer {
	return d.call(http.MethodPost, "/api/auth/register", fields{"username": username, "email": email, "code": code, "password": password})
}

func forgot(d *device, email string) answer {
	return d.call(http.MethodPost, "/api/auth/forgot-password", fields{"email": email})
}

func reset(d *device, email, code, password string) answer {
	return d.call(http.MethodPost, "/api/auth/reset-password", fields{"email": email, "code": code, "newPassword": password})
}

// resetByLink 凭信里链接带的串设新密码。
func resetByLink(d *device, link, password string) answer {
	return d.call(http.MethodPost, "/api/auth/reset-password", fields{"link": link, "newPassword": password})
}

// 注册两步 → 收信 → 登录 (用户名、换了大小写的用户名、邮箱都行) → 续期。
func TestLocal_注册到登录(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	d, name, email := e.device(1), e.name("New"), e.email("new")
	d.language = "zh-CN,zh;q=0.9"

	sendCode(d, name, email).expect(t, "发码", http.StatusNoContent, "")
	letter := e.inbox.next()
	if letter.To != email || !strings.Contains(letter.From, "Geass") || !strings.Contains(letter.Subject, "注册") {
		t.Fatalf("信不对: %+v", letter)
	}
	// 口令不合要求: 逐条说明, 验证码还能用
	weak := register(d, name, email, letter.code(t), "short").expect(t, "太短的口令", http.StatusBadRequest, "password_rejected")
	if weak.Problems == nil || (*weak.Problems)[0].Problem != "too_short" || (*(*weak.Problems)[0].Params)["min"] != 8 || !strings.Contains(weak.Message, "至少 8 位") {
		t.Errorf("没有说清哪里不合要求: %+v", weak)
	}
	var out gatewayapi.RegistrationResult
	a := register(d, name, email, letter.code(t), goodPassword)
	a.expect(t, "注册", http.StatusOK, "")
	a.into(t, &out)
	if out.User.Username != strings.ToLower(name) || out.User.Email == nil || *out.User.Email != email || len(out.User.Permissions) != 0 {
		t.Errorf("注册出来的用户不对: %+v", out.User)
	}
	// 注册完这台设备就登录好了
	d.adopt(out.Session)
	if out.Session.User.Id != out.User.Id || d.credentials == "" {
		t.Errorf("直接登录的不是这个账号, 或没有给设备凭据: %s", a.body)
	}
	d.mustWork("注册之后")
	row := e.userByName(name)
	if row.Kind != model.KindLocal || !row.EmailVerified || row.PasswordHash == nil || !strings.HasPrefix(*row.PasswordHash, "$argon2id$") || row.PasswordChangedAt == nil {
		t.Errorf("用户行不对: 种类 %d 邮箱验证 %v", row.Kind, row.EmailVerified)
	}
	for _, as := range []string{name, strings.ToUpper(name), email} {
		e.device(1).mustLogin(as, goodPassword).mustWork("用 " + as + " 登录之后")
	}
	register(d, e.name("other"), email, letter.code(t), goodPassword).expect(t, "验证码只能用一次", http.StatusBadRequest, "invalid_code")

	// 会话行记下了什么时候认证的, 没有上游
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND authenticated_at IS NOT NULL AND authenticated_at <= NOW() AND upstream IS NULL", row.ID); n != 4 {
		t.Errorf("四条会话都应记下认证时刻, 实际 %d 条", n)
	}
	// 注册完的那次也算一次登录
	e.drain()
	if n := e.count("SELECT COUNT(*) FROM user_logins WHERE user_id = ? AND login_status = ? AND device_info = 'Chrome · macOS'", row.ID, model.LoginStatusSuccess); n != 4 {
		t.Errorf("登录记录应有 4 条, 实际 %d 条", n)
	}
}

// 用户名被占: 第一步就说, 不发信。第三方账号占着的、软删的账号占着的都算; 邮箱已有账号的不说破, 改为通知那个邮箱的主人。
func TestLocal_注册时用户名与邮箱被占(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	d := e.device(1)
	third := e.account("third", func(u *model.User) {
		u.Kind, u.PasswordHash, u.Email, u.EmailVerified, u.UpstreamEmail = model.KindThirdParty, nil, nil, false, e.email("third")
	})
	gone := time.Now()
	deleted := e.account("deleted", func(u *model.User) { u.DeletedAt = &gone })
	owner := e.account("owner")
	for _, taken := range []string{third.Username, strings.ToUpper(third.Username), " " + deleted.Username + " ", owner.Username} {
		out := sendCode(d, taken, e.email("fresh")).expect(t, "被占的用户名 "+taken, http.StatusConflict, "username_taken")
		if out.Message == "" {
			t.Error("没有给用户看的说法")
		}
	}
	e.inbox.empty(e.drain)

	sendCode(d, e.name("fresh"), *owner.Email).expect(t, "邮箱已有账号", http.StatusNoContent, "")
	if letter := e.inbox.next(); letter.To != *owner.Email || sixDigits.MatchString(letter.Text) {
		t.Errorf("应给主人发一封没有验证码的通知: %+v", letter)
	}

	// 第一步之后名字才被第三方账号占走: 第二步也要在用掉验证码之前说
	sendCode(d, e.name("race"), e.email("race")).expect(t, "发码", http.StatusNoContent, "")
	code := e.inbox.next().code(t)
	e.account("race", func(u *model.User) { u.Kind, u.Email, u.EmailVerified = model.KindThirdParty, nil, false })
	register(d, e.name("race"), e.email("race"), code, goodPassword).expect(t, "名字刚被占走", http.StatusConflict, "username_taken")
	register(d, e.name("race2"), e.email("race"), code, goodPassword).expect(t, "换个名字接着用同一个验证码", http.StatusOK, "")
}

// 不开放注册时: 两步都说「不开放注册」, 不透露用户名有没有人用, 不发信。
func TestLocal_不开放注册(t *testing.T) {
	e := newLocalEnv(t, socialOptions{admission: "none"})
	d, owner := e.device(1), e.account("owner")
	for _, name := range []string{owner.Username, e.name("fresh")} {
		if out := sendCode(d, name, e.email("fresh")).expect(t, "发码", http.StatusForbidden, "method_not_allowed"); out.Message != "现在不开放注册" {
			t.Errorf("说法不对: %q", out.Message)
		}
		register(d, name, e.email("fresh"), "123456", goodPassword).expect(t, "注册", http.StatusForbidden, "method_not_allowed")
	}
	e.inbox.empty(e.drain)
	d.mustLogin(owner.Username, goodPassword) // 已有的账号照样登录

	domains := newLocalEnv(t, socialOptions{admission: "domains:allowed.example"})
	sendCode(domains.device(1), domains.name("x"), domains.email("x")).expect(t, "域名不在名单里", http.StatusForbidden, "admission_denied")
}

// 登录名不存在、口令不对、没有口令的账号: 同一个回答, 逐字节相同。停用的只有口令对了才说停用。
func TestLocal_登录失败的说法(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	e.account("nopass", func(u *model.User) { u.PasswordHash = nil })
	third := e.account("third", func(u *model.User) { u.Kind = model.KindThirdParty }) // 哪怕第三方账号的行里真有口令
	banned := e.account("banned", func(u *model.User) { u.Status = model.StatusBanned })
	gone := time.Now()
	deleted := e.account("deleted", func(u *model.User) { u.DeletedAt = &gone })

	want := e.device(1).login(user.Username, "wrong password")
	out := want.expect(t, "口令不对", http.StatusUnauthorized, "invalid_credentials")
	if out.Code != "unauthenticated" || out.Message != "用户名或密码不对" {
		t.Errorf("回答不对: %+v", out)
	}
	for step, a := range map[string]answer{
		"没有这个用户":      e.device(2).login(e.name("nobody"), goodPassword),
		"没有口令的账号":     e.device(3).login(e.name("nopass"), goodPassword),
		"第三方账号, 用户名":  e.device(4).login(third.Username, goodPassword),
		"第三方账号, 邮箱":   e.device(5).login(*third.Email, goodPassword),
		"停用的, 口令不对":   e.device(6).login(banned.Username, "wrong password"),
		"用没人用的邮箱当登录名": e.device(7).login(e.email("nobody"), goodPassword),
		"登录名是空的":      e.device(8).login("", goodPassword),
	} {
		if a.status != want.status || string(a.body) != string(want.body) {
			t.Errorf("%s: 得到 %d %s, 应与口令不对完全相同", step, a.status, a.body)
		}
	}
	for _, u := range []model.User{banned, deleted} {
		e.device(9).login(u.Username, goodPassword).expect(t, "停用的, 口令对了", http.StatusForbidden, "account_disabled")
	}
}

// 连错 10 次锁住: 口令对了也不放行, 换着大小写试算在一起; 后台看得到 (几种写法合成一个人), 解开之后马上能登。
func TestLocal_锁定与后台解锁(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user, boss := e.account("Victim"), e.admin()
	spellings := []string{user.Username, strings.ToUpper(user.Username), strings.ToLower(user.Username), *user.Email}
	for i := range 12 {
		e.device(i).login(spellings[i%3], "wrong password "+strconv.Itoa(i))
	}
	for i := range 10 {
		e.device(20+i).login(*user.Email, "wrong password")
	}
	for i, as := range spellings {
		a := e.device(40+i).login(as, goodPassword)
		out := a.expect(t, "锁着时用对的口令登 "+as, http.StatusTooManyRequests, "throttled")
		if wait, err := strconv.Atoi(a.header.Get("Retry-After")); err != nil || wait < 60 {
			t.Errorf("应说清还要等多久, Retry-After %q", a.header.Get("Retry-After"))
		}
		if !strings.Contains(out.Message, "分钟再试") {
			t.Errorf("说法不对: %q", out.Message)
		}
	}
	// 从一个来源撞很多不同的名字: 来源锁住, 从那里谁都登不上
	noisy := e.device(60)
	for i := range 50 {
		noisy.login(e.name("guess"+strconv.Itoa(i)), "wrong password")
	}
	other := e.account("other")
	noisy.login(other.Username, goodPassword).expect(t, "来源锁着", http.StatusTooManyRequests, "throttled")
	e.device(61).mustLogin(other.Username, goodPassword)
	// 误填进用户名的口令, 也锁住一个
	for i := range 11 {
		e.device(70+i).login(e.tag+"-MyRealPassword!", "x")
	}

	ctx := context.Background()
	list := func() *userv1.ListLockoutsResponse {
		resp, err := e.users.User.ListLockouts(ctx, asDevice(boss, &userv1.ListLockoutsRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		return resp.Msg
	}
	mine := func(l *userv1.ListLockoutsResponse) (accounts []*userv1.AccountLockout, address *userv1.AddressLockout) {
		for _, a := range l.GetAccounts() {
			if strings.HasPrefix(strings.ToLower(a.GetAccount().GetUsername()), e.tag) {
				accounts = append(accounts, a)
			}
		}
		for _, a := range l.GetAddresses() {
			if a.GetIp() == e.subnetOf(60)+"::" {
				address = a
			}
		}
		return accounts, address
	}
	got := list()
	accounts, address := mine(got)
	if len(accounts) != 1 || accounts[0].GetAccount().GetId() != user.ID.String() || accounts[0].GetFailures() < 10 ||
		!accounts[0].GetReleasedAt().AsTime().After(time.Now()) || accounts[0].GetLastFailedAt().AsTime().After(time.Now()) {
		t.Fatalf("锁着的账号应合成一个: %v", accounts)
	}
	if address == nil || address.GetFailures() < 50 {
		t.Fatalf("锁着的来源没有列出来: %v", got.GetAddresses())
	}
	if got.GetUnknownNames() < 1 || strings.Contains(got.String(), "MyRealPassword") {
		t.Errorf("对不上账号的只该给个数: %v", got)
	}

	release := func(req *userv1.ReleaseLockoutRequest) bool {
		resp, err := e.users.User.ReleaseLockout(ctx, asDevice(boss, req))
		if err != nil {
			t.Fatal(err)
		}
		return resp.Msg.GetReleased()
	}
	byUser := &userv1.ReleaseLockoutRequest{Target: &userv1.ReleaseLockoutRequest_UserId{UserId: user.ID.String()}}
	byAddress := &userv1.ReleaseLockoutRequest{Target: &userv1.ReleaseLockoutRequest_Ip{Ip: address.GetIp()}}
	if !release(byUser) || release(byUser) || !release(byAddress) || release(byAddress) {
		t.Error("第一次应解开, 第二次应说本来就没锁着")
	}
	if accounts, address := mine(list()); len(accounts) != 0 || address != nil {
		t.Errorf("解开之后还列着: %v %v", accounts, address)
	}
	for i, as := range spellings {
		e.device(90+i).mustLogin(as, goodPassword)
	}
	noisy.mustLogin(other.Username, goodPassword)
	if n := e.count("SELECT COUNT(*) FROM admin_operations WHERE action = 'user.lockout_release' AND target_id IN (?, ?) AND JSON_EXTRACT(after_state, '$.locked') = false", user.ID.String(), address.GetIp()); n != 2 {
		t.Errorf("两次解锁都要有操作记录, 实际 %d 条", n)
	}
}

// 同一个邮箱两边各一个账号: 找回只动本地那个, 信只发一封; 只有第三方账号的邮箱收不到信。
func TestLocal_两种账号互不相通(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	local := e.account("both")
	third := e.account("both-social", func(u *model.User) {
		u.Kind, u.PasswordHash, u.Email, u.EmailVerified = model.KindThirdParty, nil, nil, false
		u.UpstreamEmail, u.UpstreamEmailVerified = *local.Email, true
	})
	e.account("social-only", func(u *model.User) {
		u.Kind, u.PasswordHash, u.Email, u.EmailVerified = model.KindThirdParty, nil, nil, false
		u.UpstreamEmail, u.UpstreamEmailVerified = e.email("social-only"), true
	})
	d := e.device(1)
	for _, address := range []string{e.email("social-only"), e.email("nobody"), "not an address"} {
		forgot(d, address).expect(t, "申请找回 "+address, http.StatusNoContent, "") // 有没有账号都是同一个回答
	}
	e.inbox.empty(e.drain)

	forgot(d, *local.Email).expect(t, "申请找回", http.StatusNoContent, "")
	reset(d, *local.Email, e.inbox.next().code(t), "a brand new password").expect(t, "重设", http.StatusOK, "")
	if row := e.userByName(third.Username); row.PasswordHash != nil {
		t.Error("找回给第三方账号设上了口令")
	}
	e.device(2).mustLogin(*local.Email, "a brand new password")
	if a := e.device(2).login(third.Username, "a brand new password"); a.status != http.StatusUnauthorized {
		t.Errorf("第三方账号用口令登进去了: %d", a.status)
	}
	e.inbox.next() // 找回完成的通知
	e.inbox.empty(e.drain)
}

// 改密: 全部设备都退出, 改密的这一台也是; 用新口令马上登得进, 立刻能用、立刻能续期。同一秒里连着改两次也成立。
func TestLocal_改密之后的会话(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	phone, laptop := e.device(1).mustLogin(user.Username, goodPassword), e.device(2).mustLogin(user.Username, goodPassword)

	// 验证码不对: 400 而不是 401 (401 会让客户端当成令牌失效), 也没有掉线
	phone.changePassword("000000", "another good password").expect(t, "没要过验证码", http.StatusBadRequest, "invalid_code")
	phone.mustWork("验证码不对之后")

	start := time.Now().Truncate(time.Second)
	for i, next := range []string{"first new password", "second new password"} {
		phone.changePassword(phone.passwordChangeCode(), next).expect(t, "改密", http.StatusOK, "")
		if notice := e.inbox.next(); notice.To != *user.Email || notice.Subject != "密码已修改" {
			t.Errorf("改密要通知本人: %+v", notice)
		}
		phone.mustBeOut(fmt.Sprintf("第 %d 次改完, 这一台", i+1))
		phone.mustLogin(user.Username, next)
		if status := phone.use(); status != http.StatusOK {
			t.Errorf("第 %d 次改完用新口令登录, 立刻发请求得到 %d", i+1, status)
		}
	}
	t.Logf("两次改密用了 %v", time.Since(start))
	phone.mustWork("改密再登录之后")
	laptop.mustBeOut("改密之后, 另一台设备")
	e.device(3).login(user.Username, goodPassword).expect(t, "旧口令", http.StatusUnauthorized, "invalid_credentials")
	e.device(3).mustLogin(user.Username, "second new password").mustWork("用新口令登录")
}

// 找回: 之前的设备全部失效; 完成的这台直接登录好了, 立刻能用、立刻能续期; 马上用新口令再登录也一样 (同一秒里)。
func TestLocal_找回之后的会话(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	old, d := e.device(1).mustLogin(user.Username, goodPassword), e.device(2)
	forgot(d, strings.ToUpper(e.tag)+"user@example.test").expect(t, "申请找回 (大小写不同)", http.StatusNoContent, "")
	letter := e.inbox.next()
	if letter.To != *user.Email {
		t.Errorf("应寄到账号存着的地址, 实际 %s", letter.To)
	}
	reset(d, *user.Email, "000000", "a brand new password").expect(t, "码不对", http.StatusBadRequest, "invalid_code")
	reset(d, *user.Email, letter.code(t), "password").expect(t, "太常见的口令", http.StatusBadRequest, "password_rejected")
	done := reset(d, *user.Email, letter.code(t), "a brand new password")
	done.expect(t, "重设", http.StatusOK, "")
	d.passwordSet(done)
	d.mustWork("找回之后")
	e.device(3).mustLogin(user.Username, "a brand new password").mustWork("找回之后马上在另一台登录")
	old.mustBeOut("找回之后, 之前的设备")
	reset(d, *user.Email, letter.code(t), "yet another password").expect(t, "码只能用一次", http.StatusBadRequest, "invalid_code")
}

// 改邮箱: 要这条会话 10 分钟内认证过; 换完当前设备照常, 别的设备失效; 通知旧地址; 之后用新地址登录与找回。
func TestLocal_改邮箱(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	phone, laptop := e.device(1).mustLogin(user.Username, goodPassword), e.device(2).mustLogin(user.Username, goodPassword)
	phone.language = "ja"
	if err := e.db.Exec("UPDATE user_sessions SET authenticated_at = NOW() - INTERVAL 11 MINUTE WHERE user_id = ?", user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if out := phone.startEmailChange(e.email("next")).expect(t, "登录太久", http.StatusForbidden, "reauth_required"); out.ReauthMethod == nil || *out.ReauthMethod != "password" {
		t.Errorf("要说清怎么再认证: %+v", out)
	}
	tokens := phone.signedInTokens
	phone.reauth(goodPassword).expect(t, "再认证", http.StatusOK, "")
	if phone.signedInTokens != tokens {
		t.Error("近期认证不该换令牌")
	}
	phone.startEmailChange(e.email("next")).expect(t, "再认证之后", http.StatusNoContent, "")
	letter := e.inbox.next()
	if letter.To != e.email("next") {
		t.Fatalf("码应发到新地址, 实际 %s", letter.To)
	}
	confirm := func(code string) answer {
		return phone.call(http.MethodPost, "/api/v2/me/email/confirm", fields{"code": code})
	}
	confirm("000000").expect(t, "码不对", http.StatusBadRequest, "invalid_code")
	done := confirm(letter.code(t))
	done.expect(t, "确认", http.StatusOK, "")
	var changed struct {
		Email       string
		SignInAgain bool
		Session     *gatewayapi.AuthResult
	}
	if done.into(t, &changed); changed.Email != e.email("next") || changed.SignInAgain || *changed.Session.User.Email != e.email("next") {
		t.Errorf("回答不对: %s", done.body)
	}
	phone.adopt(changed.Session)
	phone.mustWork("改邮箱之后")
	laptop.mustBeOut("改邮箱之后, 另一台设备")
	if notice := e.inbox.next(); notice.To != *user.Email || !strings.Contains(notice.Text, e.email("next")) {
		t.Errorf("应通知旧地址: %+v", notice)
	}
	e.device(3).mustLogin(e.email("next"), goodPassword)
	e.device(3).login(*user.Email, goodPassword).expect(t, "旧地址", http.StatusUnauthorized, "invalid_credentials")
}

// 换版之前的数据照常: bcrypt 口令登得进、登录时升级, 升级不算改密; 之前的会话与续期令牌接着用。
func TestLocal_旧数据照常(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("old")
	before := e.device(1).mustLogin(user.Username, goodPassword)
	// 之前的会话行没有认证时刻
	if err := e.db.Exec("UPDATE user_sessions SET authenticated_at = NULL WHERE user_id = ?", user.ID).Error; err != nil {
		t.Fatal(err)
	}
	row := e.userByName(user.Username)
	if !strings.HasPrefix(*row.PasswordHash, "$argon2id$") || row.PasswordChangedAt != nil {
		t.Errorf("登录之后应升级哈希而不改修改时刻: %s %v", (*row.PasswordHash)[:10], row.PasswordChangedAt)
	}
	e.device(2).mustLogin(user.Username, goodPassword)
	before.mustWork("升级之前的会话")
	if len(e.logged("password.rehashed")) != 1 {
		t.Error("升级只该发生一次")
	}
}

// 封禁: 不管哪种账号, 手里的令牌立刻失效、续不了期、登不进来。
func TestLocal_封禁立刻生效(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss, user := e.admin(), e.account("user")
	d := e.device(1).mustLogin(user.Username, goodPassword)
	set := func(status string) {
		t.Helper()
		if _, err := e.users.User.BanUser(context.Background(), asDevice(boss, &userv1.BanUserRequest{TargetUserId: user.ID.String(), Status: status})); err != nil {
			t.Fatal(err)
		}
	}
	set("banned")
	d.mustBeOut("封禁之后")
	e.device(2).login(user.Username, goodPassword).expect(t, "封禁之后登录", http.StatusForbidden, "account_disabled")
	if lines := e.logged("session.revoked"); len(lines) != 1 || !strings.Contains(lines[0], `"reason":"status_banned"`) || !strings.Contains(lines[0], `"actor":"`) {
		t.Errorf("要留下谁踢的: %v", lines)
	}
	set("active")
	e.device(2).mustLogin(user.Username, goodPassword).mustWork("解封之后")

	resp, err := e.users.User.RevokeAccountDevices(context.Background(), asDevice(boss, &userv1.RevokeAccountDevicesRequest{UserId: user.ID.String()}))
	if err != nil || !resp.Msg.GetAtOnce() || resp.Msg.GetRevoked() != 1 {
		t.Fatalf("全部退出: %v %v", resp, err)
	}
}

// 封禁与登录、续期同时发生, 不管撞在哪一步, 事后都没有能用的令牌。
func TestLocal_封禁与登录续期同时发生(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss := e.admin()
	for round := range 6 {
		label := "race" + strconv.Itoa(round)
		user := e.account(label)
		devices := make([]*device, 6)
		for i := range devices {
			devices[i] = e.device(100*round + i)
			if i%2 == 0 {
				devices[i].mustLogin(user.Username, goodPassword)
			}
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			time.Sleep(time.Duration(round) * 8 * time.Millisecond)
			_, err := e.users.User.BanUser(context.Background(), asDevice(boss, &userv1.BanUserRequest{TargetUserId: user.ID.String(), Status: "banned"}))
			if err != nil {
				t.Error(err)
			}
		})
		for i, d := range devices {
			wg.Go(func() {
				if i%2 == 0 {
					d.renew()
				} else {
					d.login(user.Username, goodPassword)
				}
			})
		}
		wg.Wait()
		if failed := e.logged("session.revocation_write_failed"); len(failed) != 0 {
			t.Fatalf("踢会话与推纪元没做成: %v", failed)
		}
		for i, d := range devices {
			if d.access == "" {
				continue
			}
			if status := d.use(); status != http.StatusUnauthorized {
				t.Errorf("第 %d 轮第 %d 台: 封禁之后令牌还能用 (%d)", round, i, status)
			}
			if a := d.renew(); a.status != http.StatusUnauthorized {
				t.Errorf("第 %d 轮第 %d 台: 封禁之后还能续期 (%d)", round, i, a.status)
			}
		}
	}
}

// 数据库断开: 说服务暂时不可用, ⛔ 不说用户名或密码不对。
func TestLocal_数据库断开是503(t *testing.T) {
	broken := testdb.Open(t)
	e := newLocalEnv(t, socialOptions{userDB: broken})
	user := e.account("user")
	d := e.device(1).mustLogin(user.Username, goodPassword)
	e.drain()
	pool, err := broken.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	for step, a := range map[string]answer{
		"登录":     e.device(2).login(user.Username, goodPassword),
		"没有这个用户": e.device(3).login(e.name("nobody"), goodPassword),
		"注册发码":   sendCode(d, e.name("x"), e.email("x")),
		"重设密码":   reset(d, *user.Email, "123456", goodPassword),
	} {
		out := a.expect(t, step, http.StatusServiceUnavailable, "lookup_unavailable")
		if out.Message != "服务暂时不可用, 请稍后重试" || strings.Contains(string(a.body), "sql") {
			t.Errorf("%s: 说法不对: %s", step, a.body)
		}
	}
	if a := d.renew(); a.status == http.StatusUnauthorized || a.status < 500 {
		t.Errorf("续期: 得到 %d, 401 会让客户端登出", a.status)
	}
}

// 登录之后还有待办的 (现在的策略不会产生): 不算登录成功, 不给令牌, 记 ERROR。
func TestLocal_待办不算登录成功(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("must", func(u *model.User) { u.MustChange = true })
	e.device(1).login(user.Username, goodPassword).expect(t, "必须先改口令的账号", http.StatusConflict, "action_required")
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", user.ID); n != 0 {
		t.Errorf("建了 %d 条会话", n)
	}
	if !strings.Contains(e.logs.String(), `"level":"ERROR"`) {
		t.Error("没有记 ERROR")
	}
}

// 登录记录: 成功与三种失败都有, 带设备名与完整地址; 对不上账号的、已登录的人改密时输错的不记。
func TestLocal_登录记录(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user, banned := e.account("user"), e.account("banned", func(u *model.User) { u.Status = model.StatusBanned })
	d := e.device(1).mustLogin(user.Username, goodPassword)
	d.reauth("not my password").expect(t, "再认证时输错", http.StatusForbidden, "invalid_credentials")
	e.device(2).login(user.Username, "wrong password")
	e.device(2).login(e.name("nobody"), "wrong password")
	e.device(3).login(banned.Username, goodPassword)
	for range 10 {
		e.device(2).login(user.Username, "wrong password")
	}
	e.device(4).login(user.Username, goodPassword) // 锁着
	noisy := e.device(5)
	for i := range 50 {
		noisy.login(e.name("guess"+strconv.Itoa(i)), "wrong password")
	}
	quiet := e.account("quiet")
	noisy.login(quiet.Username, goodPassword) // 来源锁着
	e.drain()

	var rows []struct {
		Username, LoginStatus, FailureReason, DeviceInfo, IPAddress string
		N                                                           int
	}
	err := e.db.Raw(`SELECT u.username, l.login_status, COALESCE(l.failure_reason,'') AS failure_reason, l.device_info, l.ip_address, COUNT(*) AS n
FROM user_logins l JOIN users u ON u.id = l.user_id WHERE u.username LIKE ? GROUP BY 1,2,3,4,5 ORDER BY 1,2,3`, e.tag+"%").Scan(&rows).Error
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, r := range rows {
		got[strings.TrimPrefix(r.Username, e.tag)+" "+r.LoginStatus+" "+r.FailureReason+" "+strings.TrimPrefix(r.IPAddress, e.subnet)] = r.N
		if r.DeviceInfo != "Chrome · macOS" {
			t.Errorf("设备名 %q", r.DeviceInfo)
		}
	}
	want := map[string]int{
		"user 成功  :1::2": 1,
		// 前面改密时输错的那次计在那台登录过的设备上, 不算在这里
		"user 失败 密码错误 :2::3":                10,
		"user 失败 输错次数太多, 账号暂时锁定 :2::3":      1,
		"user 失败 输错次数太多, 账号暂时锁定 :4::5":      1,
		"banned 失败 账号已被封禁 :3::4":            1,
		"quiet 失败 这个来源输错次数太多, 暂时不让登录 :5::6": 1,
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("缺 %q × %d, 实际 %d", k, n, got[k])
		}
	}
	if len(got) != len(want) {
		t.Errorf("多了别的: %v", got)
	}
}

// 信按浏览器的语言写 (中 / 日 / 英), 都经真的 SMTP 往返。
func TestLocal_信的语言(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	for i, tc := range []struct{ accept, language, subject string }{
		{"zh-CN,zh;q=0.9,en;q=0.8", "zh-CN", "注册验证码"},
		{"ja,en-US;q=0.9", "ja", "登録の確認コード"},
		{"en-US,en;q=0.9", "en", "Your sign-up code"},
		{"fr-FR,fr;q=0.9,ja;q=0.5", "ja", "登録の確認コード"}, // 不支持的往后看
		{"", "zh-CN", "注册验证码"},                        // 没说语言用中文
		{"fr", "zh-CN", "注册验证码"},
	} {
		d := e.device(i)
		d.language = tc.accept
		sendCode(d, e.name("u"+strconv.Itoa(i)), e.email("u"+strconv.Itoa(i))).expect(t, tc.accept, http.StatusNoContent, "")
		letter := e.inbox.next()
		if letter.Subject != tc.subject || letter.Language != tc.language || !strings.Contains(letter.HTML, `<html lang="`+tc.language+`"`) {
			t.Errorf("%q: 主题 %q 语言 %q 正文:\n%s", tc.accept, letter.Subject, letter.Language, letter.Text)
		}
		if len(letter.code(t)) != 6 || letter.From != `"Geass" <noreply@example.test>` {
			t.Errorf("%q: 信的样子不对: %+v", tc.accept, letter)
		}
	}
}

// 找回与改密码的全站名额各自单独一份 (上限本身见 identitykernel 的 TestMailQuota), 注册计不到它们头上。
func TestLocal_找回的全站名额单独算(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user, d := e.account("user"), e.device(1)
	counted := func(share string) int {
		return e.count("SELECT COALESCE(SUM(fail_count), 0) FROM idp_local_counters WHERE dimension = 'send_global' AND counter_key = ?", share+":send:global")
	}
	recovery, change := counted("recovery"), counted("password_change")
	check := func(step string, wantRecovery, wantChange int) {
		t.Helper()
		if r, c := counted("recovery")-recovery, counted("password_change")-change; r != wantRecovery || c != wantChange {
			t.Errorf("%s: 找回那一份计了 %d 次, 改密码那一份 %d 次", step, r, c)
		}
	}
	d.call(http.MethodPost, "/api/auth/register/send-code", fields{"username": e.name("new"), "email": e.email("new")}).expect(t, "注册发码", http.StatusNoContent, "")
	check("注册", 0, 0)
	forgot(d, *user.Email).expect(t, "申请找回", http.StatusNoContent, "")
	check("找回", 1, 0)
	d.mustLogin(user.Username, goodPassword).startPasswordChange().expect(t, "改密发码", http.StatusNoContent, "")
	check("改密码", 1, 1)
}

// 信发不出去: 对外照样成功 (不能让人看出这个邮箱有没有账号), 日志里有一条。
func TestLocal_信发不出去要留痕(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	user := e.account("user")
	e.inbox.makeTrouble(troubleRefuse)
	forgot(e.device(1), *user.Email).expect(t, "申请找回", http.StatusNoContent, "")
	e.drain()
	if lines := e.logged("verification.send_failed"); len(lines) != 1 || !strings.Contains(lines[0], `"level":"WARN"`) || !strings.Contains(lines[0], `"reason":"recover_password"`) {
		t.Errorf("应有一条 WARN: %v", lines)
	}
}

// 口令、验证码、令牌、误填进用户名的口令都不进日志, 也不进追踪; 走一遍全部流程的成功与失败。
func TestLocal_凭证不进日志与追踪(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	d, name, email := e.device(1), e.name("secret"), e.email("secret")
	secrets := map[string]string{"误填进用户名的口令": e.tag + "Hunter2Password", "口令": "zq-first-password-x1", "错的口令": "zq-wrong-password-x2", "新口令": "zq-second-password-x3", "找回设的口令": "zq-third-password-x4", "发信的密码": "smtp-password-for-tests"}

	sendCode(d, name, email).expect(t, "发码", http.StatusNoContent, "")
	secrets["注册的验证码"] = e.inbox.next().code(t)
	register(d, name, email, secrets["注册的验证码"], secrets["口令"]).expect(t, "注册", http.StatusOK, "")
	for range 11 { // 错到锁住: 三种失败与被限事件都发一遍
		e.device(2).login(secrets["误填进用户名的口令"], secrets["错的口令"])
	}
	e.device(3).login(name, secrets["错的口令"]).expect(t, "口令不对", http.StatusUnauthorized, "invalid_credentials")
	d.mustLogin(name, secrets["口令"])
	secrets["访问令牌"], secrets["续期令牌"] = d.access, d.signedInTokens.refresh
	d.mustWork("登录之后")
	secrets["设备凭据"] = d.credentials
	d.reauth(secrets["错的口令"]).expect(t, "再认证时输错", http.StatusForbidden, "invalid_credentials")
	d.reauth(secrets["口令"]).expect(t, "再认证", http.StatusOK, "")
	secrets["改密的验证码"] = d.passwordChangeCode()
	d.changePassword("000000", secrets["新口令"]).expect(t, "验证码不对", http.StatusBadRequest, "invalid_code")
	d.changePassword(secrets["改密的验证码"], secrets["新口令"]).expect(t, "改密", http.StatusOK, "")
	secrets["改密后的设备凭据"] = d.credentials
	d.mustLogin(name, secrets["新口令"])
	secrets["改密后的访问令牌"], secrets["改密后的续期令牌"] = d.access, d.signedInTokens.refresh
	e.inbox.next() // 改密的通知
	forgot(d, email).expect(t, "申请找回", http.StatusNoContent, "")
	letter := e.inbox.next()
	secrets["找回的验证码"], secrets["找回的链接"] = letter.code(t), letter.link(t)
	resetByLink(d, secrets["找回的链接"], "short").expect(t, "凭链接设太短的", http.StatusBadRequest, "password_rejected")
	reset(d, email, secrets["找回的验证码"], secrets["找回设的口令"]).expect(t, "重设", http.StatusOK, "")
	e.drain()

	logs, traces := e.logs.String(), e.spansText()
	for label, value := range secrets {
		if value == "" {
			t.Fatalf("对照失效: 没拿到%s", label)
		}
		if len(value) == 6 { // 六位数字会碰巧出现在别的数里, 只认单独成词的
			value = `"` + value + `"`
		}
		if strings.Contains(logs, value) || strings.Contains(strings.ToLower(logs), strings.ToLower(value)) {
			t.Errorf("%s 进了日志", label)
		}
		if strings.Contains(traces, value) {
			t.Errorf("%s 进了追踪", label)
		}
	}
	for _, code := range []string{secrets["注册的验证码"], secrets["改密的验证码"], secrets["找回的验证码"]} {
		for _, line := range strings.Split(logs, "\n") {
			if strings.Contains(line, code) && !strings.Contains(line, "duration") && !strings.Contains(line, "_id") {
				t.Errorf("验证码出现在日志里: %s", line)
			}
		}
	}
	// 对照: 该有的都在 —— 搜不到不是因为没收到日志与 span
	for _, want := range []string{`"event":"login.denied"`, `"event":"login.locked"`, `"event":"account.registered"`, `"event":"password.reset"`, "/api/v2/me/password/start",
		`"reason":"reverify"`, `"source":"` + e.subnetOf(2) + `::"`, "/api/auth/reset-password", "/api/v2/me/reauth", `"event":"stepup.completed"`, e.userByName(name).ID.String()} {
		if !strings.Contains(logs, want) {
			t.Errorf("对照失效: 日志里没有 %s", want)
		}
	}
	if !strings.Contains(traces, "POST /api/auth/login") {
		t.Error("对照失效: 追踪里没有登录")
	}
}
