package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/internal/gateway/client"
)

// downAuth 模拟 auth 服务不可达: 与真实 client 同形 —— 非 Unauthenticated 的
// connect 错误原样透出 (见 client/auth_client.go 的 Verify)。
type downAuth struct{}

func (downAuth) Verify(context.Context, string) (*client.VerifyResult, error) {
	return nil, connect.NewError(connect.CodeUnavailable, errors.New("dial tcp: connection refused"))
}

// serveWithAuth 用生产默认前缀装配, 返回 (响应, 下游是否被调用)。
func serveWithAuth(t *testing.T, ac client.AuthClient, path string) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	c := prodPrefixes(t)
	mw := NewRESTAuth(ac, stubPerms{}, c.RESTPublicPathList(), c.RESTPublicPrefixList(),
		c.RESTRolePrefixList(), c.RESTAdminPrefixList(), nil,
		WithOptionalAuthPrefixes(c.RESTOptionalAuthPrefixList()))
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"role1")
	rec := httptest.NewRecorder()
	called := false
	mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)
	return rec, called
}

// ⭐ auth 不可达 ⇒ 503 且【不带】过期标记。
//
// 回 401 的后果 (2026-10-20 之前的行为): 两端客户端收到 401 就去续期, 续期失败清登录态 ——
// auth 抖一下, 在线设备全部被登出。登录必需路径与可选登录路径都要守住。
func TestRESTAuth_验签服务不可达回503而不是401(t *testing.T) {
	for _, path := range []string{
		"/api/v2/me/history",     // 必须登录
		"/api/v2/browse/library", // 可选登录, 但带了 token
	} {
		t.Run(path, func(t *testing.T) {
			rec, called := serveWithAuth(t, downAuth{}, path)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("auth 不可达时回了 %d, 期望 503 —— 401 会让客户端续期并清登录态", rec.Code)
			}
			if rec.Header().Get("X-Token-Expired") != "" {
				t.Error("不可达时不应带 X-Token-Expired, 那会诱发续期")
			}
			if called {
				t.Error("验签失败却放行到了下游")
			}
		})
	}
}

// 阴性对照: 凭据本身无效仍是 401 —— 新分支不能吞掉真正的认证失败。
func TestRESTAuth_无效凭据仍是401(t *testing.T) {
	c := prodPrefixes(t)
	mw := NewRESTAuth(stubAuth{}, stubPerms{}, c.RESTPublicPathList(), c.RESTPublicPrefixList(),
		c.RESTRolePrefixList(), c.RESTAdminPrefixList(), nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v2/me/history", nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"forged")
	rec := httptest.NewRecorder()
	mw.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("无效 token 被放行")
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无效 token 回了 %d, 期望 401", rec.Code)
	}
}
