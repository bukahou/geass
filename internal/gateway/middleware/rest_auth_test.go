package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bukahou/geass-v3/internal/gateway/client"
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
		return &client.VerifyResult{Claims: map[string]any{
			// ⭐ userId 现在是 UUID 字符串。用数字 claim 的旧写法会让
			// extractUserID 拿到 float64 —— 那是本次改动顺手消掉的 2^53 隐患。
			"userId":   "01a06f96-1dd6-7209-baa8-7b608578bba" + string(token[len(token)-1]),
			"username": "tester",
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
type stubPerms struct{ fail bool }

func (s stubPerms) GetPermissions(_ context.Context, userID string) ([]string, error) {
	if s.fail {
		return nil, errors.New("下游炸了")
	}
	switch userID[len(userID)-1] {
	case '2':
		return []string{"content:adult"}, nil
	case '3':
		return []string{"user:manage"}, nil
	default:
		// ⭐ 空集是正常返回, 不是错误。
		return []string{}, nil
	}
}

// 与生产 envDefault 保持一致 —— 前缀清单变了而测试没跟上时, 这里应当先红。
func newTestMiddleware() *RESTAuthMiddleware {
	return newTestMiddlewareWith(stubPerms{})
}

func newTestMiddlewareWith(pc client.PermissionClient) *RESTAuthMiddleware {
	return NewRESTAuth(
		stubAuth{},
		pc,
		[]string{"/api/anime", "/api/drama", "/api/movie", "/api/album", "/api/tracks", "/api/tags", "/api/auth"},
		[]string{"/api/av", "/api/uraanime", "/api/threed", "/api/clip"},
		[]string{"/api/admin"},
		nil,
	)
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
	// 媒体浏览与登录注册无需 token
	for _, p := range []string{"/api/anime/query", "/api/drama/detail", "/api/movie/ranking", "/api/auth/login", "/api/tags"} {
		if got := serve(t, p, ""); got != http.StatusOK {
			t.Errorf("%s 无 token 应放行, got %d", p, got)
		}
	}
}

func TestRESTAuth_RolePrefixes_AdultGate(t *testing.T) {
	cases := []struct {
		path, token string
		want        int
	}{
		{"/api/av/query", "", http.StatusUnauthorized},    // 未登录
		{"/api/av/query", "bad", http.StatusUnauthorized}, // 验签失败
		{"/api/av/query", "role1", http.StatusForbidden},  // 无权限
		{"/api/av/query", "role2", http.StatusOK},         // 有 content:adult
		// ⭐⭐ 语义变化 (2026-09-05): 只有 user:manage 的管理员【不再自动】
		// 获得成人内容权限。
		//
		// 旧模型的 role 是【档位阶梯】(role>=2), 所以 admin(3) 顺带满足 VIP(2)。
		// 新模型的权限【互相独立】—— 「能管人」与「能看成人内容」是两件事,
		// 它们碰巧在旧设计里被同一个数字的大小关系绑在了一起。
		//
		// ⚠️ 这是【收紧】而不是回归: 最小权限原则。需要两者的账号显式授两条,
		// 或者授 `*`。本仓的 Wuxiafeng / claude 就是 `*`。
		{"/api/av/query", "role3", http.StatusForbidden},
		{"/api/uraanime/query", "role1", http.StatusForbidden},
		{"/api/threed/rank", "role1", http.StatusForbidden},
		{"/api/clip/rank", "role1", http.StatusForbidden},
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
	for _, c := range cases {
		if got := serve(t, "/api/admin/users", c.token); got != c.want {
			t.Errorf("/api/admin/users token=%q: got %d, want %d", c.token, got, c.want)
		}
	}
}

// 未归入任何前缀的路径必须落到"默认需登录", 而不是默认放行 ——
// 新端点上线时忘了分类, 应当是拒绝而非裸奔。
func TestRESTAuth_UnclassifiedDefaultsToDeny(t *testing.T) {
	for _, p := range []string{"/api/history/list", "/api/favorite/list", "/api/profile", "/api/some-brand-new-endpoint"} {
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
	req := httptest.NewRequest(http.MethodPost, "/api/history/list", nil)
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
	// ⭐ /api/history 不是受限前缀 → 【不查权限】→ 不注入 X-User-Permissions。
	// 这是刻意的: 热路径不该为一次它用不到的调用付钱。
	if gotPerms != "" {
		t.Errorf("未命中受限前缀却注入了权限 header (%q) —— "+
			"那意味着每个已登录请求都白查了一次权限", gotPerms)
	}
}

// ⭐ TestRESTAuth_受限前缀才查权限并注入
func TestRESTAuth_受限前缀才查权限并注入(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/admin/users", nil)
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
	for _, path := range []string{"/api/admin/users", "/api/av/query"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set(AuthHeaderName, BearerPrefix+"role3")
		rec := httptest.NewRecorder()
		mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatalf("%s: 查权限失败时放行了 —— 一次下游故障变成一次越权", path)
		}
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: 期望 403, 得到 %d", path, rec.Code)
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
		"X-User-Role":          "9", // 旧头
	}

	// ⚠️ 覆盖【四类路径】—— 缺口正是出在"不受限但已登录"那一类上。
	cases := []struct {
		name  string
		path  string
		token string
	}{
		{"公开路径(无 token)", "/api/anime/query", ""},
		{"公开路径(带 token)", "/api/anime/query", "role1"},
		{"⭐ 已登录但不受限", "/api/history/list", "role1"}, // ← 缺口所在
		{"受限-成人", "/api/av/query", "role2"},
		{"受限-admin", "/api/admin/users", "role3"},
		{"未登录被拒的路径", "/api/history/list", ""},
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
		})
	}
}

// ⭐ TestRESTAuth_剥离发生在公开前缀判断之前
//
// 公开路径【也会走到下游】(media 浏览要透传 metadata)。
// 若剥离写在公开前缀判断之后, 公开路径就成了伪造头的直通车。
func TestRESTAuth_剥离发生在公开前缀判断之前(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/anime/query", nil)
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
