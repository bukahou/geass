package internal

import (
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/bukahou/geass/internal/gateway/account"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// userRow 直接从库里读回的用户行。
func (e *socialEnv) userRow(userID string) model.User {
	e.t.Helper()
	id, err := binuuid.Parse(userID)
	if err != nil {
		e.t.Fatal(err)
	}
	var u model.User
	if err := e.db.Where("id = ?", id).Take(&u).Error; err != nil {
		e.t.Fatalf("读用户 %s: %v", userID, err)
	}
	return u
}

func landsOn(t *testing.T, landing *url.URL, want string) {
	t.Helper()
	if landing.String() != want {
		t.Errorf("落在 %s, 期望 %s", landing, want)
	}
}

// 第一次登录自动建号, 再次登录进同一个账号并刷新资料; 会话行、登录记录与令牌都对得上。
func TestSocialLogin_首次建号_再次进同一个账号(t *testing.T) {
	e := newSocialEnv(t, socialOptions{})
	who := e.person("alice")
	begun := time.Now().Add(-2 * time.Second)
	landing := e.browser().signIn(who, "/anime/1")
	if !strings.HasPrefix(landing.String(), webOrigin+"/auth/callback#") {
		t.Fatalf("落在 %s", landing.Redacted())
	}
	first := mustSignedIn(t, landing)
	if first.next != "/anime/1" || first.expiry == "" {
		t.Errorf("落点里的 next=%q expires_in=%q", first.next, first.expiry)
	}

	row := e.userRow(first.userID)
	if row.Kind != model.KindThirdParty || row.PasswordHash != nil || row.InternalID == nil || *row.InternalID == "" {
		t.Errorf("新账号: 种类 %d, 有口令 %v, 有稳定键 %v", row.Kind, row.PasswordHash != nil, row.InternalID != nil)
	}
	if row.Email != nil || row.EmailVerified || row.UpstreamEmail != who.Email || !row.UpstreamEmailVerified {
		t.Errorf("上游的邮箱只能写 upstream_email: email=%v verified=%v upstream=%q/%v", row.Email, row.EmailVerified, row.UpstreamEmail, row.UpstreamEmailVerified)
	}
	if row.DisplayName != who.Name || row.AvatarURL != who.Picture || row.Username != e.tag+"-alice" {
		t.Errorf("新账号的资料: %q %q %q", row.DisplayName, row.AvatarURL, row.Username)
	}
	if row.LastLoginAt == nil {
		t.Error("没记最后登录时间")
	}

	var session model.Session
	if err := e.db.Where("id = ?", first.sessionID).Take(&session).Error; err != nil {
		t.Fatalf("令牌里的会话在库里没有: %v", err)
	}
	if session.Upstream == nil || *session.Upstream != "google" || session.AuthenticatedAt == nil ||
		session.AuthenticatedAt.Before(begun) || session.AuthenticatedAt.After(time.Now().Add(2*time.Second)) {
		t.Errorf("会话的来历: upstream=%v authenticated_at=%v", session.Upstream, session.AuthenticatedAt)
	}
	if session.DeviceInfo != "Chrome · macOS" || session.IPAddress != browserIP {
		t.Errorf("会话的设备 %q、来源 %q, 期望网关解析的那个地址 (⛔ 不是浏览器自己写的)", session.DeviceInfo, session.IPAddress)
	}
	id, _ := binuuid.Parse(first.userID)
	if n := e.count("SELECT COUNT(*) FROM user_logins WHERE user_id = ? AND login_status = ? AND ip_address = ? AND device_info = ?",
		id, model.LoginStatusSuccess, browserIP, "Chrome · macOS"); n != 1 {
		t.Errorf("登录记录 %d 条, 期望 1", n)
	}

	who.Name, who.Picture, who.Email = "改了名字", "https://img.example.test/new", e.tag+"-new@example.test"
	again := mustSignedIn(t, e.browser().signIn(who, ""))
	if again.userID != first.userID || again.sessionID == first.sessionID {
		t.Errorf("再次登录进了账号 %s 会话 %s, 第一次是 %s / %s", again.userID, again.sessionID, first.userID, first.sessionID)
	}
	if again.next != "" {
		t.Errorf("没带 next 却回来了 %q", again.next)
	}
	refreshed := e.userRow(first.userID)
	if refreshed.DisplayName != who.Name || refreshed.AvatarURL != who.Picture || refreshed.UpstreamEmail != who.Email || refreshed.Username != row.Username {
		t.Errorf("再次登录后的资料: %q %q %q, 用户名 %q", refreshed.DisplayName, refreshed.AvatarURL, refreshed.UpstreamEmail, refreshed.Username)
	}
	if n := e.count("SELECT COUNT(*) FROM users WHERE username LIKE ?", e.tag+"%"); n != 1 {
		t.Errorf("两次登录之后有 %d 个账号", n)
	}
}

// 同一个新来的人在几个浏览器里同时登录: 都登得进, 只有一个账号、一条身份。
func TestSocialLogin_并发首登只有一个账号(t *testing.T) {
	e := newSocialEnv(t, socialOptions{})
	who := e.person("race")
	const browsers = 6
	var (
		wg       sync.WaitGroup
		start    = make(chan struct{})
		accounts = make([]string, browsers)
		errs     = make([]error, browsers)
	)
	for i := range browsers {
		// 先各自走到「上游已同意、还没回调」, 再一起回来: 撞的就是建号那一步
		b := e.browser()
		authorize, err := b.toUpstream("")
		if err != nil {
			t.Fatal(err)
		}
		callback, err := b.approve(authorize, who)
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			landing, err := b.tryFollow(callback.String())
			if err != nil {
				errs[i] = err
				return
			}
			in, err := parseSignedIn(landing)
			accounts[i], errs[i] = in.userID, err
		}()
	}
	close(start)
	wg.Wait()
	for i := range browsers {
		if errs[i] != nil || accounts[i] != accounts[0] {
			t.Errorf("第 %d 个浏览器: 账号 %q, 错误 %v; 期望都进 %q", i, accounts[i], errs[i], accounts[0])
		}
	}
	if n := e.count("SELECT COUNT(*) FROM users WHERE username LIKE ?", e.tag+"%"); n != 1 {
		t.Errorf("留下 %d 个账号, 期望 1", n)
	}
	if n := e.count("SELECT COUNT(*) FROM identities WHERE subject = ?", who.Key); n != 1 {
		t.Errorf("留下 %d 条身份, 期望 1", n)
	}
}

// 登录之后能回到哪里: 本站路径与 App 的回调; 外站地址与近似的写法一律丢掉, 令牌只会落到自己的前端。
func TestSocialLogin_登录后回到哪里(t *testing.T) {
	e := newSocialEnv(t, socialOptions{})
	who := e.person("next")
	for next, want := range map[string]struct{ base, next string }{
		"/anime/1?ep=2":                         {webOrigin + "/auth/callback", "/anime/1?ep=2"},
		"geass://auth/callback":                 {"geass://auth/callback", ""},
		"geass://auth/callback?then=/anime/123": {"geass://auth/callback?then=/anime/123", ""},
		"https://evil.example.test/":            {webOrigin + "/auth/callback", ""},
		"//evil.example.test":                   {webOrigin + "/auth/callback", ""},
		"geass://auth/callback.evil":            {webOrigin + "/auth/callback", ""},
	} {
		landing := e.browser().signIn(who, next)
		base, _, _ := strings.Cut(landing.String(), "#")
		if in := mustSignedIn(t, landing); base != want.base || in.next != want.next {
			t.Errorf("next=%q: 落在 %q, 带回 next=%q; 期望 %q, %q", next, base, in.next, want.base, want.next)
		}
	}
}

// 用户在上游取消: 送回发起方。
func TestSocialLogin_在上游取消(t *testing.T) {
	e := newSocialEnv(t, socialOptions{})
	for next, want := range map[string]string{
		"/anime/1":              webOrigin + "/auth/callback?oidc_error=cancelled",
		"geass://auth/callback": "geass://auth/callback?oidc_error=cancelled",
	} {
		b := e.browser()
		authorize, err := b.toUpstream(next)
		if err != nil {
			t.Fatal(err)
		}
		q := url.Values{"error": {"access_denied"}, "state": {authorize.Query().Get("state")}}
		landsOn(t, b.follow(authorize.Query().Get("redirect_uri")+"?"+q.Encode()), want)
	}
}

// 往返状态对不上 (同一个回调再打开一次、换了浏览器、乱填的状态): 只能落到网页的回调页, 这时不知道发起方是谁。
func TestSocialLogin_状态失效(t *testing.T) {
	e := newSocialEnv(t, socialOptions{})
	want := webOrigin + "/auth/callback?oidc_error=state"
	b := e.browser()
	authorize, err := b.toUpstream("geass://auth/callback")
	if err != nil {
		t.Fatal(err)
	}
	callback, err := b.approve(authorize, e.person("state"))
	if err != nil {
		t.Fatal(err)
	}
	landsOn(t, e.browser().follow(callback.String()), want) // 别的浏览器拿到这个回调地址
	mustSignedIn(t, b.follow(callback.String()))
	landsOn(t, b.follow(callback.String()), want) // 本人再打开一次
	landsOn(t, b.follow(e.gatewayURL+"/api/auth/federation/google/callback?code=x&state=made-up"), want)
	landsOn(t, b.follow(e.gatewayURL+"/api/auth/federation/unknown/start"), want) // 不认识的上游名也不停在报错页
}

// 停用的账号登不进, 也不留下会话。
func TestSocialLogin_账号停用(t *testing.T) {
	e := newSocialEnv(t, socialOptions{})
	who := e.person("banned")
	in := mustSignedIn(t, e.browser().signIn(who, ""))
	id, _ := binuuid.Parse(in.userID)
	if err := e.db.Exec("UPDATE users SET status = ? WHERE id = ?", model.StatusBanned, id).Error; err != nil {
		t.Fatal(err)
	}
	landsOn(t, e.browser().signIn(who, "geass://auth/callback"), "geass://auth/callback?oidc_error=banned")
	landsOn(t, e.browser().signIn(who, "/anime/1"), webOrigin+"/auth/callback?oidc_error=banned")
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", id); n != 1 {
		t.Errorf("停用之后会话变成 %d 条, 期望仍是 1", n)
	}
}

// 准入不放行: 新来的什么都不建; 已经有账号的照常登录 (准入只管建号)。
func TestSocialLogin_不准入(t *testing.T) {
	open := newSocialEnv(t, socialOptions{})
	member := open.person("member")
	in := mustSignedIn(t, open.browser().signIn(member, ""))

	e := newSocialEnv(t, socialOptions{admission: "none"})
	landsOn(t, e.browser().signIn(e.person("stranger"), ""), webOrigin+"/auth/callback?oidc_error=not_admitted")
	if n := e.count("SELECT COUNT(*) FROM users WHERE username LIKE ?", e.tag+"%") + e.count("SELECT COUNT(*) FROM identities WHERE subject LIKE ?", e.tag+"%"); n != 0 {
		t.Errorf("准入不放行却建了 %d 行", n)
	}
	if again := mustSignedIn(t, e.browser().signIn(member, "")); again.userID != in.userID {
		t.Errorf("已有账号登录进了 %s, 期望 %s", again.userID, in.userID)
	}
}

// 上游取不到: user 服务照常起来, 点登录回到发起方并说明暂时不可用。
func TestSocialLogin_上游不可用(t *testing.T) {
	e := newSocialEnv(t, socialOptions{upstreamDown: true})
	for next, want := range map[string]string{
		"/anime/1":              webOrigin + "/auth/callback?oidc_error=upstream",
		"geass://auth/callback": "geass://auth/callback?oidc_error=upstream",
	} {
		landing, err := e.browser().toUpstream(next)
		if err != nil {
			t.Fatal(err)
		}
		landsOn(t, landing, want)
	}
}

// 网关已经切过来、user 服务还没配上游: 同样说明暂时不可用, 不是 404。
func TestSocialLogin_没配上游(t *testing.T) {
	e := newSocialEnv(t, socialOptions{kernelOff: true})
	for path, want := range map[string]string{
		"/api/auth/oidc/start?next=/anime/1":                                webOrigin + "/auth/callback?oidc_error=upstream",
		"/api/auth/oidc/start?next=geass://auth/callback":                   "geass://auth/callback?oidc_error=upstream",
		"/api/auth/oidc/start?next=https://evil.example.test":               webOrigin + "/auth/callback?oidc_error=upstream",
		"/api/auth/federation/google/callback?code=x&state=y&next=/anime/1": webOrigin + "/auth/callback?oidc_error=upstream",
	} {
		landsOn(t, e.browser().follow(e.gatewayURL+path), want)
	}
}

// 开关是 akasha 时, 原来那条往返照旧: 建号、再次登录、取消、停用。
func TestSocialLogin_走akasha照旧(t *testing.T) {
	e := newSocialEnv(t, socialOptions{mode: account.SocialLoginAkasha})
	who := e.person("legacy")
	landing := e.browser().signIn(who, "/anime/1")
	if !strings.HasPrefix(landing.String(), webOrigin+"/auth/callback#") {
		t.Fatalf("落在 %s", landing.Redacted())
	}
	first := mustSignedIn(t, landing)
	if first.next != "/anime/1" || first.expiry == "" {
		t.Errorf("落点里的 next=%q expires_in=%q", first.next, first.expiry)
	}
	row := e.userRow(first.userID)
	if row.Kind != model.KindThirdParty || row.InternalID != nil {
		t.Errorf("旧的那条建的账号: 种类 %d, 稳定键 %v; 期望第三方、没有稳定键", row.Kind, row.InternalID)
	}
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE id = ? AND authenticated_at IS NULL AND upstream IS NULL AND ip_address = ? AND device_info = ?",
		first.sessionID, browserIP, "Chrome · macOS"); n != 1 {
		t.Error("旧的那条建的会话变了样")
	}
	if again := mustSignedIn(t, e.browser().signIn(who, "geass://auth/callback")); again.userID != first.userID {
		t.Errorf("再次登录进了 %s, 期望 %s", again.userID, first.userID)
	}
	b := e.browser()
	authorize, err := b.toUpstream("geass://auth/callback")
	if err != nil {
		t.Fatal(err)
	}
	q := url.Values{"error": {"access_denied"}, "state": {authorize.Query().Get("state")}}
	landsOn(t, b.follow(authorize.Query().Get("redirect_uri")+"?"+q.Encode()), "geass://auth/callback?oidc_error=cancelled")
}

// 同一个账号有两条身份 (akasha 与 google): 两条路进同一个账号。
func TestSocialLogin_两条身份进同一个账号(t *testing.T) {
	old := newSocialEnv(t, socialOptions{mode: account.SocialLoginAkasha})
	who := old.person("both")
	first := mustSignedIn(t, old.browser().signIn(who, ""))
	id, _ := binuuid.Parse(first.userID)
	if err := old.db.Create(&model.Identity{UserID: id, Provider: "google", Subject: who.Key}).Error; err != nil {
		t.Fatal(err)
	}

	e := newSocialEnv(t, socialOptions{mode: account.SocialLoginKernel})
	if in := mustSignedIn(t, e.browser().signIn(who, "")); in.userID != first.userID {
		t.Errorf("经 google 登录进了 %s, 期望 %s", in.userID, first.userID)
	}
	if row := e.userRow(first.userID); row.InternalID != nil {
		t.Errorf("登录给老账号补上了稳定键 %q", *row.InternalID)
	}
	back := newSocialEnv(t, socialOptions{mode: account.SocialLoginAkasha})
	if in := mustSignedIn(t, back.browser().signIn(who, "")); in.userID != first.userID {
		t.Errorf("再经 akasha 登录进了 %s, 期望 %s", in.userID, first.userID)
	}
	if n := e.count("SELECT COUNT(*) FROM users WHERE username LIKE ?", old.tag+"%"); n != 1 {
		t.Errorf("有 %d 个账号, 期望 1", n)
	}
}

// 授权码、往返状态、令牌、稳定键不进日志, 也不进追踪; 走一遍成功、失败与并发撞约束。
func TestSocialLogin_凭证不进日志与追踪(t *testing.T) {
	e := newSocialEnv(t, socialOptions{})
	who := e.person("secret")
	secrets := map[string]string{}
	remember := func(label, value string) {
		if len(value) < 8 {
			t.Fatalf("%s 太短 (%q), 搜它说明不了什么", label, value)
		}
		secrets[label+"/"+value[:4]] = value
	}

	b := e.browser()
	authorize, err := b.toUpstream("/anime/1")
	if err != nil {
		t.Fatal(err)
	}
	remember("状态", authorize.Query().Get("state"))
	remember("nonce", authorize.Query().Get("nonce"))
	callback, err := b.approve(authorize, who)
	if err != nil {
		t.Fatal(err)
	}
	remember("授权码", callback.Query().Get("code"))
	in := mustSignedIn(t, b.follow(callback.String()))
	remember("访问令牌", in.access)
	remember("续期令牌", in.refresh)
	remember("稳定键", *e.userRow(in.userID).InternalID)
	remember("上游编号", who.Key)
	b.follow(callback.String()) // 状态失效那条路

	// 撞稳定键: 身份行没了、用户行还在, 这个人再来登录 —— 数据库会报唯一约束冲突, 错误原文里带着那个值
	if err := e.db.Exec("DELETE FROM identities WHERE subject = ?", who.Key).Error; err != nil {
		t.Fatal(err)
	}
	mustSignedIn(t, e.browser().signIn(who, ""))
	if !strings.Contains(e.logs.String(), "duplicated key") {
		t.Fatal("没有走到撞唯一约束的那条路, 下面搜不到说明不了什么")
	}

	logs, traces := e.logs.String(), e.spansText()
	for label, value := range secrets {
		for _, form := range []string{value, url.QueryEscape(value)} {
			if strings.Contains(logs, form) {
				t.Errorf("%s 进了日志", label)
			}
			if strings.Contains(traces, form) {
				t.Errorf("%s 进了追踪", label)
			}
		}
	}
	// 对照: 该有的都在 —— 搜不到不是因为没收到日志与 span
	for _, want := range []string{`"event":"upstream.signed_in"`, `"event":"upstream.failed"`, `"reason":"state"`, `"provider":"google"`, "/api/auth/federation/google/callback", in.userID} {
		if !strings.Contains(logs, want) {
			t.Errorf("对照失效: 日志里没有 %s", want)
		}
	}
	for _, want := range []string{"GET /api/auth/federation/{provider}/callback", "url.full=http://", "/api/auth/federation/google/callback"} {
		if !strings.Contains(traces, want) {
			t.Errorf("对照失效: 追踪里没有 %s", want)
		}
	}
}

// 事件的级别: 登录成败是 INFO, 不能打成告警。
func TestSocialLogin_事件的级别(t *testing.T) {
	e := newSocialEnv(t, socialOptions{})
	mustSignedIn(t, e.browser().signIn(e.person("level"), ""))
	e.browser().follow(e.gatewayURL + "/api/auth/federation/google/callback?code=x&state=made-up")
	seen := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(e.logs.String()), "\n") {
		var record struct{ Level, Event string }
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(record.Event, "upstream.") {
			seen[record.Event] = record.Level
		}
	}
	if seen["upstream.signed_in"] != "INFO" || seen["upstream.failed"] != "INFO" {
		t.Errorf("事件的级别: %v", seen)
	}
}

// spansText 全部 span 的名字、状态与属性拼成一段文字, 用来搜。
func (e *socialEnv) spansText() string {
	var b strings.Builder
	for _, span := range e.spans.Ended() {
		b.WriteString(describeSpan(span) + "\n")
	}
	return b.String()
}

func describeSpan(span sdktrace.ReadOnlySpan) string {
	var b strings.Builder
	b.WriteString(span.Name() + " " + span.Status().Description)
	for _, attr := range span.Attributes() {
		b.WriteString(" " + string(attr.Key) + "=" + attr.Value.Emit())
	}
	for _, event := range span.Events() {
		for _, attr := range event.Attributes {
			b.WriteString(" " + string(attr.Key) + "=" + attr.Value.Emit())
		}
	}
	return b.String()
}
