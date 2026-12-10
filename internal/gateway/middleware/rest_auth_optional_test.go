package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// 免登录浏览 (用户 2026-10-11 裁定): 可选登录前缀上, 没带 token = 访客; 带了照常验签。
// ⭐ 全部用【生产默认值】装配 (prodPrefixes), ⛔ 不手抄前缀表 —— 理由见 prodPrefixes 的注释。

// optionalServe 返回 (状态码, 下游看到的 X-User-Id)。token 为 "" 时不带 Authorization。
func optionalServe(t *testing.T, path, token string, extra http.Header) (int, string) {
	t.Helper()
	c := prodPrefixes(t)
	mw := NewRESTAuth(stubAuth{}, stubPerms{}, c.RESTPublicPathList(), c.RESTPublicPrefixList(),
		c.RESTRolePrefixList(), c.RESTAdminPrefixList(), nil,
		WithOptionalAuthPrefixes(c.RESTOptionalAuthPrefixList()))
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range extra {
		req.Header[k] = v
	}
	if token != "" {
		req.Header.Set(AuthHeaderName, BearerPrefix+token)
	}
	var seenUser string
	rec := httptest.NewRecorder()
	mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUser = r.Header.Get(MetadataKeyUserID)
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)
	return rec.Code, seenUser
}

func TestRESTAuth_可选登录_访客放行且无身份(t *testing.T) {
	for _, p := range []string{
		"/api/v2/browse/library",
		"/api/v2/browse/anime/recent",
		"/api/v2/browse/by-facet",
		"/api/v2/browse/song/random",
		"/api/v2/detail/anime/1",
		"/api/v2/search",
	} {
		code, user := optionalServe(t, p, "", nil)
		if code != http.StatusOK || user != "" {
			t.Errorf("%s 访客应放行且不带身份, 实际 %d / user=%q", p, code, user)
		}
	}
}

// ⭐ 带了 token 就照常验签: 合法 → 注入身份 (登录用户不被当访客); 无效 → 401 (⛔ 不降级成访客)。
func TestRESTAuth_可选登录_带token照常验签(t *testing.T) {
	if code, user := optionalServe(t, "/api/v2/detail/anime/1", "role1", nil); code != http.StatusOK || user == "" {
		t.Errorf("合法 token 应注入身份, 实际 %d / user=%q", code, user)
	}
	if code, _ := optionalServe(t, "/api/v2/detail/anime/1", "bogus", nil); code != http.StatusUnauthorized {
		t.Errorf("无效 token 应 401 让客户端刷新, ⛔ 不降级成访客; 实际 %d", code)
	}
}

// ⭐ 成人 / admin 前缀优先: 即使落在 /api/v2/browse 下也要登录; /me 不在可选表里。
func TestRESTAuth_可选登录_不放宽受限路径(t *testing.T) {
	for _, p := range []string{
		"/api/v2/browse/voice",
		"/api/v2/browse/voice/shuffle",
		"/api/v2/browse/av/actresses",
		"/api/v2/browse/uraanime/1/related",
		"/api/v2/admin/users",
		"/api/v2/me/history",
		"/api/v2/me/profile",
		"/api/auth/sessions",
	} {
		if code, _ := optionalServe(t, p, "", nil); code != http.StatusUnauthorized {
			t.Errorf("%s 访客应 401, 实际 %d", p, code)
		}
	}
}

// ⭐ 访客伪造身份头: 第 0 步无条件剥离, 下游看到的仍是"没有用户"。
func TestRESTAuth_可选登录_访客伪造身份头被剥离(t *testing.T) {
	forged := http.Header{}
	forged.Set(MetadataKeyUserID, "01a06f96-1dd6-7209-baa8-7b608578bba2")
	forged.Set(MetadataKeyPermissions, "*")
	if code, user := optionalServe(t, "/api/v2/browse/library", "", forged); code != http.StatusOK || user != "" {
		t.Errorf("伪造的 X-User-Id 应被剥离, 实际 %d / user=%q", code, user)
	}
}
