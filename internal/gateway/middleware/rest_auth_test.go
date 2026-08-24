package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// stubAuth 按 token 字面量返回固定 claims, 不触网。
// token "role1"/"role2"/"role3" 分别代表普通用户 / VIP / admin; "bad" 代表验签失败。
type stubAuth struct{}

func (stubAuth) Verify(_ context.Context, token string) (*client.VerifyResult, error) {
	switch token {
	case "role1", "role2", "role3":
		// claim 键与生产一致: userId (不是 sub) —— extractUserID 只认这个;
		// 用 float64 因为真实 JWT 经 JSON 解码后数字就是 float64。
		return &client.VerifyResult{Claims: map[string]any{
			"userId":   float64(42),
			"username": "tester",
			"role":     string(token[len(token)-1]),
		}}, nil
	default:
		return nil, client.ErrTokenInvalid
	}
}

// 与生产 envDefault 保持一致 —— 前缀清单变了而测试没跟上时, 这里应当先红。
func newTestMiddleware() *RESTAuthMiddleware {
	return NewRESTAuth(
		stubAuth{},
		[]string{"/api/anime", "/api/drama", "/api/movie", "/api/album", "/api/tracks", "/api/tags", "/api/auth"},
		[]string{"/api/av", "/api/uraanime", "/api/threed", "/api/clip"}, 2,
		[]string{"/api/admin"}, 3,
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
		{"/api/av/query", "", http.StatusUnauthorized},        // 未登录
		{"/api/av/query", "bad", http.StatusUnauthorized},     // 验签失败
		{"/api/av/query", "role1", http.StatusForbidden},      // 普通用户
		{"/api/av/query", "role2", http.StatusOK},             // VIP
		{"/api/av/query", "role3", http.StatusOK},             // admin 更高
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

// /api-old/* 是废弃端点的观察期路径, 前缀匹配前要归一化回 /api/。
// 少了这一步, /api-old/av 不命中 role 前缀 = 成人门禁被整体绕过。
// 这条锁住的是 rest_auth.go 里那段归一化, 删 /api-old 时才可以一并删。
func TestRESTAuth_ApiOldNormalization(t *testing.T) {
	if got := serve(t, "/api-old/av/list", "role1"); got != http.StatusForbidden {
		t.Fatalf("/api-old/av 普通用户应 403 (门禁不可绕过), got %d", got)
	}
	if got := serve(t, "/api-old/av/list", "role2"); got != http.StatusOK {
		t.Errorf("/api-old/av VIP 应放行, got %d", got)
	}
	if got := serve(t, "/api-old/anime", ""); got != http.StatusOK {
		t.Errorf("/api-old/anime 公开前缀应放行, got %d", got)
	}
	if got := serve(t, "/api-old/admin/users", "role2"); got != http.StatusForbidden {
		t.Errorf("/api-old/admin VIP 应 403, got %d", got)
	}
}

// 验签通过后必须把身份注入 header, 下游 service 靠它做 ownership 检查。
func TestRESTAuth_InjectsIdentityHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/history/list", nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"role2")
	rec := httptest.NewRecorder()

	var gotUserID, gotRole, gotName string
	newTestMiddleware().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = r.Header.Get(MetadataKeyUserID)
		gotRole = r.Header.Get(MetadataKeyRole)
		gotName = r.Header.Get(MetadataKeyUsername)
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)

	if gotUserID != "42" || gotRole != "2" || gotName != "tester" {
		t.Fatalf("注入的身份 header 不符: userID=%q role=%q name=%q", gotUserID, gotRole, gotName)
	}
}
