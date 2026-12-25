package middleware

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// 网关的每一种响应都带同一组安全响应头, 不管是哪一层回的: 限量 (413)、CORS 预检、验签 (401 / 403)、
// 路由表 (404)、处理函数 (200 / 500 / 跳转)。层次与 cmd/gateway 的装配相同。
func Test安全响应头_每种响应都带(t *testing.T) {
	const allowedOrigin = "https://web.example.com"
	api := http.NewServeMux()
	api.HandleFunc("GET /api/open", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
	api.HandleFunc("GET /api/open/broken", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	api.HandleFunc("GET /api/open/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "state", Value: "abc", HttpOnly: true})
		http.Redirect(w, r, "https://login.example.com/authorize?state=abc", http.StatusFound)
	})
	auth := NewRESTAuth(stubAuth{}, stubPerms{}, nil, []string{"/api/open"}, nil, []string{"/api/v2/admin"}, nil)
	mux := http.NewServeMux()
	mux.Handle("/api/", NewCORS([]string{allowedOrigin})(auth.Handler(api)))
	gateway := SecurityHeaders(NewRequestLimits(BodyLimits{Ordinary: 10, Admin: 10}, time.Second)(mux))

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Robots-Tag":           "noindex, nofollow",
		"Referrer-Policy":        "no-referrer",
		"X-Frame-Options":        "DENY",
	}
	for _, tc := range []struct {
		name, method, path, body string
		header                   map[string]string
		wantCode                 int
	}{
		{name: "成功", method: http.MethodGet, path: "/api/open", wantCode: http.StatusOK},
		{name: "没登录", method: http.MethodGet, path: "/api/me", wantCode: http.StatusUnauthorized},
		{name: "没权限", method: http.MethodGet, path: "/api/v2/admin", header: map[string]string{"Authorization": "Bearer role1"}, wantCode: http.StatusForbidden},
		{name: "接口里没有的地址", method: http.MethodGet, path: "/api/open/nope", wantCode: http.StatusNotFound},
		{name: "接口以外的地址", method: http.MethodGet, path: "/nope", wantCode: http.StatusNotFound},
		{name: "请求体过大", method: http.MethodPost, path: "/api/open", body: strings.Repeat("a", 11), wantCode: http.StatusRequestEntityTooLarge},
		{name: "处理出错", method: http.MethodGet, path: "/api/open/broken", wantCode: http.StatusInternalServerError},
		{name: "跳去登录", method: http.MethodGet, path: "/api/open/login", wantCode: http.StatusFound},
		{name: "跨域预检", method: http.MethodOptions, path: "/api/open", header: map[string]string{"Origin": allowedOrigin, "Access-Control-Request-Method": http.MethodGet}, wantCode: http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			for k, v := range tc.header {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			gateway.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("状态码应为 %d, 实际 %d (用例没走到想测的那一层)", tc.wantCode, rec.Code)
			}
			for name, value := range want {
				if got := rec.Header().Values(name); !slices.Equal(got, []string{value}) {
					t.Errorf("%s 应为 [%s], 实际 %q", name, value, got)
				}
			}
			switch tc.name {
			case "跳去登录":
				if rec.Header().Get("Location") != "https://login.example.com/authorize?state=abc" || !strings.HasPrefix(rec.Header().Get("Set-Cookie"), "state=abc") {
					t.Errorf("跳转地址与 cookie 应原样保留, 实际 %v", rec.Header())
				}
			case "跨域预检":
				if rec.Header().Get("Access-Control-Allow-Origin") != allowedOrigin {
					t.Errorf("预检应照常放行名单里的来源, 实际 %v", rec.Header())
				}
			}
		})
	}
}
