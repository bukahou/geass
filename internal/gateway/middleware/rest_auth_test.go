package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/config"
)

// stubAuth 按 token 字面量返回固定 claims, 不触网。
//
// ⚠️ token 名保留 role1/role2/role3 只是为了少改一堆调用点, 语义已变:
// 它们现在代表【三个不同的用户】, 权限由 stubPerms 决定。
// ⭐ 权限【不在 claims 里】—— 这正是 §22.4 决定④, 门禁要现查。
type stubAuth struct{}

func (stubAuth) Verify(_ context.Context, token string) (*client.VerifyResult, error) {
	switch token {
	case "role1", "role2", "role3":
		return &client.VerifyResult{Claims: &authv1.AccessClaims{
			UserId:   "01a06f96-1dd6-7209-baa8-7b608578bba" + string(token[len(token)-1]),
			Username: "tester",
			// ⛔ 这里【没有】权限字段, 这是刻意的。
		}}, nil
	default:
		return nil, client.ErrTokenInvalid
	}
}

// stubPerms 按 user_id 尾号返回权限, 模拟 user.GetPermissions。
//
// 尾号 1 = 无权限 / 2 = content:adult / 3 = user:manage。
// "boom" 尾号触发查询失败, 用于验"查不到权限时拒绝而不是放行"。
type stubPerms struct {
	fail   bool
	banned bool
}

func (s stubPerms) GetPermissions(_ context.Context, userID string) ([]string, bool, error) {
	if s.fail {
		return nil, false, errors.New("下游炸了")
	}
	active := !s.banned
	switch userID[len(userID)-1] {
	case '2':
		return []string{"content:adult"}, active, nil
	case '3':
		return []string{"user:manage"}, active, nil
	default:
		// ⭐ 空集是正常返回, 不是错误。
		return []string{}, active, nil
	}
}

func newTestMiddleware() *RESTAuthMiddleware {
	return newTestMiddlewareWith(stubPerms{})
}

// prodPrefixes 读取【生产 envDefault 本身】, ⛔ 不是手抄一份副本。
//
// ⚠️ 这里原先是三个硬编码的字符串切片, 顶着一句
// "前缀清单变了而测试没跟上时, 这里应当先红" 的注释。那句话是错的:
// 副本不会因为原件变了就变红 —— 它只会安静地继续测一份【已经不存在】的配置。
// 2026-09-05 的 /api/auth/sessions 缺口就活在这个盲区里:
// 测试全绿, 测的却是与生产不同的前缀表。
//
// ⭐ 改成从 config 解析真正的默认值后, "测试与生产漂移" 在结构上不可能发生。
func prodPrefixes(t *testing.T) config.Config {
	t.Helper()
	// ⚠️ 逐个 Unsetenv: 本机若导出过这些变量, 读到的就不是 envDefault 了。
	for _, k := range []string{
		"GEASS_GATEWAY_REST_PUBLIC_PREFIXES",
		"GEASS_GATEWAY_REST_ROLE_PREFIXES",
		"GEASS_GATEWAY_REST_ADMIN_PREFIXES",
		"GEASS_GATEWAY_REST_OPTIONAL_AUTH_PREFIXES",
	} {
		t.Setenv(k, "") // t.Setenv 会在测试结束时自动还原
		os.Unsetenv(k)
	}
	// 无缺省值的安全开关与这里要测的前缀表无关, 给个值让解析通过
	t.Setenv("GEASS_AKASHA_COOKIE_SECURE", "true")
	t.Setenv("GEASS_GATEWAY_REVOCATION_STORE", "none")
	t.Setenv("GEASS_GATEWAY_CORS_ORIGINS", "https://geass.example.com")
	var c config.Config
	if err := env.Parse(&c); err != nil {
		t.Fatalf("解析 gateway 配置默认值失败: %v", err)
	}
	return c
}

func newTestMiddlewareWith(pc client.PermissionClient) *RESTAuthMiddleware {
	return newTestMiddlewareCfg(nil, pc)
}

func newTestMiddlewareCfg(t *testing.T, pc client.PermissionClient) *RESTAuthMiddleware {
	paths := []string{"/api/auth/login", "/api/auth/register", "/api/auth/register/send-code",
		"/api/auth/forgot-password", "/api/auth/reset-password", "/api/auth/refresh", "/api/auth/logout"}
	pub := []string{"/api/auth/oidc"}
	role := []string{"/api/v2/browse/av", "/api/v2/browse/uraanime", "/api/v2/browse/threed", "/api/v2/browse/clip"}
	admin := []string{"/api/v2/admin"}
	if t != nil {
		c := prodPrefixes(t)
		paths, pub, role, admin = c.RESTPublicPathList(), c.RESTPublicPrefixList(), c.RESTRolePrefixList(), c.RESTAdminPrefixList()
	}
	return NewRESTAuth(stubAuth{}, pc, paths, pub, role, admin, nil)
}

// TestRESTAuth_豁免表与生产默认值一致 是上面那段注释的【可执行版本】。
//
// ⚠️ 判据用真实的 isPublic, ⛔ 不用 hasAnyPrefix ——
// 这条测试的旧版本正是拿 hasAnyPrefix 当判据的, 于是它【无法发现前缀匹配本身的问题】:
// 用被测对象的一半去验被测对象, 前缀延伸出来的端点在它眼里永远是"应该公开的"。
func TestRESTAuth_豁免表与生产默认值一致(t *testing.T) {
	c := prodPrefixes(t)
	mw := NewRESTAuth(stubAuth{}, stubPerms{},
		c.RESTPublicPathList(), c.RESTPublicPrefixList(),
		c.RESTRolePrefixList(), c.RESTAdminPrefixList(), nil)

	// ⭐ /api/auth 【整棵子树】不得作为公开前缀 —— 那正是 sessions 缺口的成因。
	for _, p := range c.RESTPublicPrefixList() {
		if p == "/api/auth" || p == "/api/auth/" {
			t.Fatalf("⛔ 公开前缀含 %q: 它会把整个 auth 子树变成公开, "+
				"新加的需登录端点 (如 /api/auth/sessions) 将从不被验签", p)
		}
	}

	// 自带凭证或无需身份的端点必须仍然公开 —— 漏列会把登录流程打断。
	for _, p := range []string{
		"/api/auth/login", "/api/auth/register", "/api/auth/register/send-code",
		"/api/auth/forgot-password", "/api/auth/reset-password",
		"/api/auth/refresh", "/api/auth/logout",
		"/api/auth/oidc/start", "/api/auth/oidc/callback",
	} {
		if !mw.isPublic(p) {
			t.Errorf("%s 应当公开, 却不免认证 —— 登录流程会断", p)
		}
	}

	// ⭐ 靠 x-user-id / sid 判定身份的端点必须【不】公开。
	for _, p := range []string{"/api/auth/sessions", "/api/auth/sessions/42"} {
		if mw.isPublic(p) {
			t.Errorf("⛔ %s 免认证了: 它需要登录, 公开意味着永远拿不到 x-user-id", p)
		}
	}

	// ⭐⭐ 这次修的形状本身: 在已豁免路径后面接任何东西, 都【不】得被顺带放行。
	//
	// 两个宿主各撞过一次同一形状:
	//   · melete 阶段 4 的第一个新端点 /auth/password/change 撞上清单里的 /auth/password
	//     ⇒ 前缀匹配下改密端点会变成公开的 (任何人改任何人密码)
	//   · 本仓的 /api/auth/register/send-code 免认证是对的, 但它成立的原因是恰好落在
	//     /api/auth/register 前缀下 —— 同一形状, 只是撞对了方向
	// ⛔ 所以这些必须全部拒绝, 哪怕它们今天还不存在。
	for _, p := range []string{
		"/api/auth/login-anything",     // 生产实测返回 404 而非 401 (说明穿过了认证层)
		"/api/auth/logout-all",         // 像是将来会加的"登出全部设备"
		"/api/auth/refresh-debug",      //
		"/api/auth/register/verify",    // 像是将来会加的"查邮箱是否已注册"
		"/api/auth/reset-password-x",   //
		"/api/auth/forgot-password/v2", //
	} {
		if mw.isPublic(p) {
			t.Errorf("⛔⛔ %s 被顺带放行了 —— 前缀匹配又回来了。"+
				"忘记登记的新端点必须【要求认证】而不是放弃认证", p)
		}
	}

}

// TestRESTAuth_会话端点需登录 走真实中间件, 断言的是【行为】而非配置。
func TestRESTAuth_会话端点需登录(t *testing.T) {
	for _, p := range []string{"/api/auth/sessions", "/api/auth/sessions/42"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		reached := false
		newTestMiddlewareCfg(t, stubPerms{}).Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			reached = true
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(rec, req)
		if reached {
			t.Errorf("⛔ %s 无 token 时到达了下游 —— 它必须先被验签拦住", p)
		}
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s 无 token 应 401, got %d", p, rec.Code)
		}
	}

	// ⭐ 带合法 token 时必须放行【并注入 x-user-id】——
	// 否则下游那句 "缺少 x-user-id header" 会以 401 的形式重现。
	req := httptest.NewRequest(http.MethodGet, "/api/auth/sessions", nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"role1")
	rec := httptest.NewRecorder()
	var gotUserID string
	newTestMiddlewareCfg(t, stubPerms{}).Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = r.Header.Get(MetadataKeyUserID)
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/auth/sessions 带合法 token 应放行, got %d", rec.Code)
	}
	if gotUserID == "" {
		t.Error("⛔ 放行了但没注入 x-user-id —— 下游会 401, 功能等同于坏的")
	}
}

func serve(t *testing.T, path, token string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, nil)
	if token != "" {
		req.Header.Set(AuthHeaderName, BearerPrefix+token)
	}
	rec := httptest.NewRecorder()
	newTestMiddleware().Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)
	return rec.Code
}

func TestRESTAuth_PublicPrefixes(t *testing.T) {
	// 登录与第三方登录无需 token。⚠️ 这里的每个路径都必须是真实存在的端点。
	for _, p := range []string{"/api/auth/login", "/api/auth/oidc/start", "/api/auth/oidc/callback"} {
		if got := serve(t, p, ""); got != http.StatusOK {
			t.Errorf("%s 无 token 应放行, got %d", p, got)
		}
	}
}

// TestRESTAuth_前缀命中必须落在路径段边界 钉住 hasAnyPrefix 的边界语义。
//
// ⛔ 纯文本前缀会让 "/api/x" 蒙对 "/api/xyz/query" —— 一条本意只覆盖 /api/x 的
// 前缀会悄悄覆盖 /api/xyz 整棵子树。
func TestRESTAuth_前缀命中必须落在路径段边界(t *testing.T) {
	mw := NewRESTAuth(stubAuth{}, stubPerms{},
		nil, []string{"/api/auth/oidc"}, nil, nil, nil)

	for _, c := range []struct {
		path string
		want bool
		why  string
	}{
		{"/api/auth/oidc", true, "前缀自身"},
		{"/api/auth/oidc/start", true, "下一段"},
		{"/api/auth/oidc/x/y", true, "更深的段"},
		{"/api/auth/oidcsomething", false, "⛔ 只是文本相同, 不是同一个路径段"},
		{"/api/auth/oidc-admin", false, "⛔ 同上, 连字符接续"},
		{"/api/auth/oid", false, "更短"},
	} {
		if got := mw.isPublic(c.path); got != c.want {
			t.Errorf("isPublic(%q) = %v, want %v —— %s", c.path, got, c.want, c.why)
		}
	}
}

func TestRESTAuth_RolePrefixes_AdultGate(t *testing.T) {
	cases := []struct {
		path, token string
		want        int
	}{
		{"/api/v2/browse/av/recent", "", http.StatusUnauthorized},    // 未登录
		{"/api/v2/browse/av/recent", "bad", http.StatusUnauthorized}, // 验签失败
		{"/api/v2/browse/av/recent", "role1", http.StatusForbidden},  // 无权限
		{"/api/v2/browse/av/recent", "role2", http.StatusOK},         // 有 content:adult
		// ⭐⭐ 语义变化 (2026-09-05): 只有 user:manage 的管理员【不再自动】
		// 获得成人内容权限。
		//
		// 旧模型的 role 是【档位阶梯】(role>=2), 所以 admin(3) 顺带满足 VIP(2)。
		// 新模型的权限【互相独立】—— 「能管人」与「能看成人内容」是两件事,
		// 它们碰巧在旧设计里被同一个数字的大小关系绑在了一起。
		//
		// ⚠️ 这是【收紧】而不是回归: 最小权限原则。需要两者的账号显式授两条,
		// 或者授 `*`。本仓的 Wuxiafeng / claude 就是 `*`。
		{"/api/v2/browse/av/recent", "role3", http.StatusForbidden},
		{"/api/v2/browse/uraanime/recent", "role1", http.StatusForbidden},
		{"/api/v2/browse/threed/recent", "role1", http.StatusForbidden},
		{"/api/v2/browse/clip/recent", "role1", http.StatusForbidden},
	}
	for _, c := range cases {
		if got := serve(t, c.path, c.token); got != c.want {
			t.Errorf("%s token=%q: got %d, want %d", c.path, c.token, got, c.want)
		}
	}
}

func TestRESTAuth_AdminPrefixes(t *testing.T) {
	cases := []struct {
		token string
		want  int
	}{
		{"", http.StatusUnauthorized},
		{"role1", http.StatusForbidden},
		{"role2", http.StatusForbidden}, // VIP 仍不够
		{"role3", http.StatusOK},
	}
	// ⭐ 用【生产 envDefault】装配 (newTestMiddlewareCfg(t, …)): 管理端点 (/api/v2/admin) 必须要 user:manage ——
	//   漏了它就只剩下游 requireAdmin 一道。⛔ 不用 serve(): 那是手写的前缀表, 验不出默认值漏项。
	mw := newTestMiddlewareCfg(t, stubPerms{})
	for _, path := range []string{"/api/v2/admin/users", "/api/v2/admin/overview", "/api/v2/admin/watch-report",
		"/api/v2/admin/shell", "/api/v2/admin/works", "/api/v2/admin/works/av/1", "/api/v2/admin/tags"} {
		for _, c := range cases {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			if c.token != "" {
				req.Header.Set(AuthHeaderName, BearerPrefix+c.token)
			}
			rec := httptest.NewRecorder()
			mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })).ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Errorf("%s token=%q: got %d, want %d", path, c.token, rec.Code, c.want)
			}
		}
	}
}

// 未归入任何前缀的路径必须落到"默认需登录", 而不是默认放行 ——
// 新端点上线时忘了分类, 应当是拒绝而非裸奔。
func TestRESTAuth_UnclassifiedDefaultsToDeny(t *testing.T) {
	for _, p := range []string{"/api/v2/me/history", "/api/v2/me/favorites", "/api/profile", "/api/some-brand-new-endpoint"} {
		if got := serve(t, p, ""); got != http.StatusUnauthorized {
			t.Errorf("%s 未分类路径无 token 应 401 (默认拒绝), got %d", p, got)
		}
		if got := serve(t, p, "role1"); got != http.StatusOK {
			t.Errorf("%s 未分类路径登录后应放行, got %d", p, got)
		}
	}
}

// 验签通过后必须把身份注入 header, 下游 service 靠它做 ownership 检查。
func TestRESTAuth_InjectsIdentityHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v2/me/history", nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"role2")
	rec := httptest.NewRecorder()

	var gotUserID, gotPerms, gotName string
	newTestMiddleware().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = r.Header.Get(MetadataKeyUserID)
		gotPerms = r.Header.Get(MetadataKeyPermissions)
		gotName = r.Header.Get(MetadataKeyUsername)
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)

	if gotUserID != "01a06f96-1dd6-7209-baa8-7b608578bba2" || gotName != "tester" {
		t.Fatalf("注入的身份 header 不符: userID=%q name=%q", gotUserID, gotName)
	}
	// ⭐ /api/v2/me/history 不是受限前缀 → 【不查权限】→ 不注入 X-User-Permissions。
	// 这是刻意的: 热路径不该为一次它用不到的调用付钱。
	if gotPerms != "" {
		t.Errorf("未命中受限前缀却注入了权限 header (%q) —— "+
			"那意味着每个已登录请求都白查了一次权限", gotPerms)
	}
}

// ⭐ TestRESTAuth_受限前缀才查权限并注入
func TestRESTAuth_受限前缀才查权限并注入(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v2/admin/users", nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"role3") // 尾号 3 → user:manage
	rec := httptest.NewRecorder()

	var gotPerms string
	newTestMiddleware().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPerms = r.Header.Get(MetadataKeyPermissions)
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("有 user:manage 应放行, got %d", rec.Code)
	}
	if gotPerms != "user:manage" {
		t.Errorf("受限路径应注入权限 header, 得到 %q", gotPerms)
	}
}

// ⭐⭐ TestRESTAuth_查权限失败必须拒绝
//
// 这条是本组最重要的一条: 下游故障时【拒绝】而不是放行。
// 一次 503 的代价远小于一次越权, 而"查不到就放行"是这类门禁最常见的写法。
func TestRESTAuth_查权限失败必须拒绝(t *testing.T) {
	mw := newTestMiddlewareWith(stubPerms{fail: true})
	for _, path := range []string{"/api/v2/admin/users", "/api/v2/browse/av/recent"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set(AuthHeaderName, BearerPrefix+"role3")
		rec := httptest.NewRecorder()
		mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatalf("%s: 查权限失败时放行了 —— 一次下游故障变成一次越权", path)
		}
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: 期望 503 (现在确认不了, 不是没有权限), 得到 %d", path, rec.Code)
		}
	}
}

// ============ 伪造身份头必须被剥离 (2026-09-05 缺口回归) ============

// ⭐⭐ TestRESTAuth_伪造身份头必须被剥离
//
// # 这条测试为什么存在
//
// 2026-09-05 的权限改造引入过一个缺口: 权限头改成"只在命中受限前缀时注入",
// 而中间件【没有任何 Header.Del】。于是在"已登录但不是受限前缀"的路径上,
// 客户端自己发的 X-User-Permissions: * 原样透传到下游 —— 而下游信它。
//
// ⚠️ 当时代码里写着一句错误的安全论证:
//
//	「下游看到的是缺失, 而 admin 对缺失的处置是拒绝(fail-closed), 这是对的」
//
// 那句话把"缺失"和"攻击者可控"混为一谈了。fail-closed 防的是"没有",
// 防不了"有一个伪造的"。
//
// ⭐ 所以这条测试断言的不是"某个路径安全", 而是【所有路径上伪造头都不到下游】。
func TestRESTAuth_伪造身份头必须被剥离(t *testing.T) {
	forged := map[string]string{
		MetadataKeyUserID:      "01a06f96-1dd6-7209-baa8-7b608578bbaf", // 冒充别人
		MetadataKeyPermissions: "*",                                    // ⭐ 冒充超管
		MetadataKeyUsername:    "victim",
		// ⭐ 冒充别人的会话 —— 伪造成功的话可以吊销任意会话 (批次二新增)
		MetadataKeySessionID: "999999",
		"X-User-Role":        "9", // 旧头
	}

	// ⚠️ 覆盖【四类路径】—— 缺口正是出在"不受限但已登录"那一类上。
	cases := []struct {
		name  string
		path  string
		token string
	}{
		{"公开路径(无 token)", "/api/auth/oidc/start", ""},
		{"公开路径(带 token)", "/api/auth/oidc/start", "role1"},
		{"⭐ 已登录但不受限", "/api/v2/me/history", "role1"}, // ← 缺口所在
		{"受限-成人", "/api/v2/browse/av/recent", "role2"},
		{"受限-admin", "/api/v2/admin/users", "role3"},
		{"未登录被拒的路径", "/api/v2/me/history", ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, c.path, nil)
			for k, v := range forged {
				req.Header.Set(k, v)
			}
			if c.token != "" {
				req.Header.Set(AuthHeaderName, BearerPrefix+c.token)
			}

			var got map[string]string
			rec := httptest.NewRecorder()
			newTestMiddleware().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = map[string]string{
					MetadataKeyUserID:      r.Header.Get(MetadataKeyUserID),
					MetadataKeyPermissions: r.Header.Get(MetadataKeyPermissions),
					MetadataKeyUsername:    r.Header.Get(MetadataKeyUsername),
					MetadataKeySessionID:   r.Header.Get(MetadataKeySessionID),
					"X-User-Role":          r.Header.Get("X-User-Role"),
				}
				w.WriteHeader(http.StatusOK)
			})).ServeHTTP(rec, req)

			if got == nil {
				return // 请求被中间件拒了, 没到下游 —— 也是安全的
			}

			// ⛔ 伪造的权限【绝不能】到达下游。
			if got[MetadataKeyPermissions] == "*" {
				t.Fatalf("伪造的 %s: * 透传到了下游 —— 提权", MetadataKeyPermissions)
			}
			// ⛔ 伪造的用户身份同样不能。
			if got[MetadataKeyUserID] == forged[MetadataKeyUserID] {
				t.Fatalf("伪造的 %s 透传到了下游 —— 可冒充任意用户", MetadataKeyUserID)
			}
			if got[MetadataKeyUsername] == "victim" {
				t.Errorf("伪造的 %s 透传到了下游", MetadataKeyUsername)
			}
			// ⛔ 已废弃的旧头也不能 —— 尚未改完的下游可能还在读它。
			if got["X-User-Role"] != "" {
				t.Errorf("已废弃的 X-User-Role 透传到了下游: %q", got["X-User-Role"])
			}
			// ⛔ 伪造的会话 id 同样不能 —— 它能用来吊销任意会话。
			//
			// ⚠️ 本轮 stubAuth 的 claims 里没有 sid, 所以下游【应当拿不到】任何值。
			// 若拿到 "999999" 就说明客户端发的那个原样透传了。
			if got[MetadataKeySessionID] == "999999" {
				t.Fatalf("伪造的 %s 透传到了下游 —— 可吊销任意会话", MetadataKeySessionID)
			}
		})
	}
}

// ⭐ TestRESTAuth_剥离发生在公开前缀判断之前
//
// 公开路径【也会走到下游】。
// 若剥离写在公开前缀判断之后, 公开路径就成了伪造头的直通车。
func TestRESTAuth_剥离发生在公开前缀判断之前(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/oidc/start", nil)
	req.Header.Set(MetadataKeyPermissions, "*")
	req.Header.Set(MetadataKeyUserID, "01a06f96-1dd6-7209-baa8-7b608578bbaf")

	var perms, uid string
	rec := httptest.NewRecorder()
	newTestMiddleware().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		perms = r.Header.Get(MetadataKeyPermissions)
		uid = r.Header.Get(MetadataKeyUserID)
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("公开路径应放行, got %d", rec.Code)
	}
	if perms != "" || uid != "" {
		t.Fatalf("公开路径透传了伪造身份: perms=%q uid=%q —— "+
			"剥离必须在公开前缀判断【之前】", perms, uid)
	}
}

// ⭐ TestRESTAuth_封禁在受限前缀上立即生效
func TestRESTAuth_封禁在受限前缀上立即生效(t *testing.T) {
	mw := newTestMiddlewareWith(stubPerms{banned: true})
	for _, path := range []string{"/api/v2/admin/users", "/api/v2/browse/av/recent"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set(AuthHeaderName, BearerPrefix+"role3") // 有 user:manage
		rec := httptest.NewRecorder()
		mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: 被封禁的用户应当 403, 得到 %d —— "+
				"status 随权限查询顺路回传, 所以受限前缀上封禁是【立即】生效的",
				path, rec.Code)
		}
	}
}

// ⭐⭐ TestRESTAuth_封禁的残留窗口是已知限制
//
// # ⛔ 这条测试断言的是一个【已知限制】, 不是缺陷 —— 读到这里请先读完再动手
//
// 被封禁的用户在【非受限路径】(收藏 / 历史 / 个人资料) 上仍然能通过,
// 直到他手上那张 access token 过期 (≤ GEASS_USER_ACCESS_TTL)。
//
// 成因: 网关只在命中受限前缀时才调 user.GetPermissions —— 而 status
// 正是搭那次调用的便车回来的。非受限路径不调, 也就拿不到 status。
//
// # ⚠️ 为什么这样是【对的】而不是偷懒
//
// 让每个已登录请求都查一次账号状态, 会把 history/favorite 这类热路径
// 的成本整个加回来 —— 而那正是我们刻意省下的。
// ⭐ 而受限前缀之所以受限, 正因为它们是风险高的那些: 成人内容、管理后台。
// 所以"能立即封住的"与"最需要立即封住的"是同一批路径, 不是巧合。
// 残留窗口里被封用户碰得到的只有【他自己的】收藏与历史。
//
// # ⛔ 若你想"修"它, 先想清楚这三点
//
//  1. 每请求查一次 = 热路径多一次 RPC(即使有缓存)。收益是把一个≤TTL 的
//     窗口缩到 0, 而那个窗口里能做的只有读写自己的数据。
//  2. 缩短 ACCESS_TTL 是更便宜的杠杆 (一行配置), 已呈用户。
//  3. ⚠️ 把这条测试改绿或删掉【不算修】—— 它在这里正是为了让下一个人
//     看见这个取舍, 而不是把它当 bug 顺手"修"成全路径查询。
func TestRESTAuth_封禁的残留窗口是已知限制(t *testing.T) {
	mw := newTestMiddlewareWith(stubPerms{banned: true})

	// /api/v2/me/history 不是受限前缀 → 不查权限 → 拿不到 status → 放行
	req := httptest.NewRequest(http.MethodPost, "/api/v2/me/history", nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"role1")
	rec := httptest.NewRecorder()
	mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("非受限路径上被封用户【当前设计下应当仍能通过】(得到 %d)。\n"+
			"若这里变成 403, 说明有人改成了「每个已登录请求都查一次状态」——\n"+
			"那不一定错, 但它把热路径的成本加了回来, 请确认那是一次有意的决定,\n"+
			"并连同本测试的注释一起更新。", rec.Code)
	}
	t.Log("✅ 已知限制成立: 非受限路径上封禁要等 access token 过期 (≤ACCESS_TTL)")
}

// ============ 吊销纪元 (批次三 D1) ============

type stubRevocationStore struct {
	epochs map[string]time.Time
	fail   bool
}

func (s stubRevocationStore) LoadEpoch(_ context.Context, id string) (time.Time, bool, error) {
	if s.fail {
		return time.Time{}, false, errors.New("redis 炸了")
	}
	e, ok := s.epochs[id]
	return e, ok, nil
}
func (s stubRevocationStore) AdvanceEpoch(context.Context, string, time.Time) error { return nil }
func (s stubRevocationStore) PurgeEpochs(context.Context, time.Time) (int64, error) { return 0, nil }

// serveWithRevocation 走真实中间件, 断言的是【行为】。
func serveWithRevocation(
	t *testing.T, store localaccount.EpochStore, iat time.Time,
) (status int, reachedDownstream bool, injectedUserID string) {
	t.Helper()
	mw := newTestMiddlewareCfg(t, stubPerms{})
	mw = NewRESTAuth(stubAuthWithIAT{iat: iat}, stubPerms{},
		prodPrefixes(t).RESTPublicPathList(),
		prodPrefixes(t).RESTPublicPrefixList(),
		prodPrefixes(t).RESTRolePrefixList(),
		prodPrefixes(t).RESTAdminPrefixList(),
		nil,
		WithRevocationChecker(localaccount.NewRevocationChecker(store)))

	req := httptest.NewRequest(http.MethodPost, "/api/v2/me/history", nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"role1")
	rec := httptest.NewRecorder()
	mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reachedDownstream = true
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)

	// ⚠️⚠️ 必须读【请求对象】而不是下游看到的 header。
	//
	// 我第一版是在下游 handler 里读的 —— 而拒绝时下游【根本不执行】,
	// 于是那个断言永远是空串, 永远通过。⛔ 一个无法失败的测试比没有测试更糟:
	// 它会让人以为这条性质被守住了。
	// (实测: 把判定挪到注入之后, 那一版测试【没有变红】。)
	//
	// 中间件是就地改 r.Header 的, 所以请求对象上留着痕迹, 那才是证据。
	injectedUserID = req.Header.Get(MetadataKeyUserID)
	return rec.Code, reachedDownstream, injectedUserID
}

// stubAuthWithIAT 让 iat 可控。
type stubAuthWithIAT struct{ iat time.Time }

func (s stubAuthWithIAT) Verify(_ context.Context, token string) (*client.VerifyResult, error) {
	if token != "role1" {
		return nil, client.ErrTokenInvalid
	}
	return &client.VerifyResult{
		Claims:   &authv1.AccessClaims{UserId: "01a06f96-1dd6-7702-80d3-b4df65d278bc", Username: "u1"},
		IssuedAt: s.iat,
	}, nil
}

func TestRESTAuth_吊销纪元(t *testing.T) {
	const uid = "01a06f96-1dd6-7702-80d3-b4df65d278bc"
	epoch := time.Now().Truncate(time.Second)

	t.Run("没有纪元 → 放行", func(t *testing.T) {
		code, reached, _ := serveWithRevocation(t, stubRevocationStore{epochs: map[string]time.Time{}}, epoch)
		if code != http.StatusOK || !reached {
			t.Errorf("从没吊销过的用户应放行, got %d reached=%v", code, reached)
		}
	})

	t.Run("⭐ 签发早于纪元 → 拒绝, 且【不得】到达下游", func(t *testing.T) {
		store := stubRevocationStore{epochs: map[string]time.Time{uid: epoch}}
		code, reached, injected := serveWithRevocation(t, store, epoch.Add(-time.Minute))
		if code != http.StatusUnauthorized {
			t.Errorf("应 401, got %d", code)
		}
		if reached {
			t.Error("⛔ 已吊销的 token 到达了下游")
		}
		// ⚠️ 这条是【纵深防御】而不是在修一个当下的漏洞:
		// 拒绝之后本来就不会执行下游。⛔ 但注入完再拒绝, 意味着将来
		// 谁在这两步之间插一个"某些情况下继续往下走"的分支, 就会
		// 把一个已吊销用户的身份原样交给下游 —— 而那种改动看起来
		// 完全无害。把判定放在注入之前, 让那件事【无法发生】。
		if injected != "" {
			t.Error("⛔ 拒绝时请求对象上已经带了 x-user-id —— " +
				"吊销判定必须在注入【之前】")
		}
	})

	t.Run("⭐⭐ 与纪元同一秒 → 放行 (改密重签的 token 总是落在同一秒)", func(t *testing.T) {
		store := stubRevocationStore{epochs: map[string]time.Time{uid: epoch}}
		code, reached, _ := serveWithRevocation(t, store, epoch)
		if code != http.StatusOK || !reached {
			t.Errorf("⛔ iat 与纪元相等时被拒 —— 改密后重签出的 access token "+
				"与纪元【总是】落在同一秒, 这会让每次改密都以'立刻掉线'收场, got %d", code)
		}
	})

	t.Run("⭐ 存储故障 → fail-open 放行 (⛔ 不得 fail-closed)", func(t *testing.T) {
		code, reached, _ := serveWithRevocation(t, stubRevocationStore{fail: true}, epoch.Add(-time.Hour))
		if code != http.StatusOK || !reached {
			t.Errorf("⛔ Redis 故障时拒绝了请求 —— 那等于 'Redis 抖动 = 全站掉线', "+
				"违反 pkg/cache 立的第一条约束, got %d", code)
		}
	})

	t.Run("登出所有人 → 每个人之前签的都失效", func(t *testing.T) {
		store := stubRevocationStore{epochs: map[string]time.Time{"": epoch}} // 空串 = 全站纪元
		if code, reached, _ := serveWithRevocation(t, store, epoch.Add(-time.Minute)); code != http.StatusUnauthorized || reached {
			t.Errorf("早于全站纪元签的应 401, got %d reached=%v", code, reached)
		}
		if code, reached, _ := serveWithRevocation(t, store, epoch); code != http.StatusOK || !reached {
			t.Errorf("之后签的应放行, got %d reached=%v", code, reached)
		}
	})

	t.Run("未配置纪元时不影响任何请求", func(t *testing.T) {
		code, reached, _ := serveWithRevocation(t, nil, epoch.Add(-time.Hour))
		if code != http.StatusOK || !reached {
			t.Errorf("未启用时应全部放行, got %d", code)
		}
	})
}
