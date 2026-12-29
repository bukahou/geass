package authlimit

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/internal/gateway/sourcelimit"
)

func uniform(burst int) Quotas {
	q := sourcelimit.Quota{PerMinute: 60, Burst: burst}
	return Quotas{Login: q, Registration: q, Recovery: q, SocialStart: q}
}

func newLimited(quotas Quotas) http.Handler {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return Middleware(quotas, func(w http.ResponseWriter, _ *http.Request, err error) {
		if connect.CodeOf(err) != connect.CodeResourceExhausted {
			panic(err)
		}
		w.WriteHeader(http.StatusTooManyRequests)
	})(ok)
}

func send(h http.Handler, method, path, address string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if address != "" {
		r.Header.Set("CF-Connecting-IP", address)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func blocked(t *testing.T, w *httptest.ResponseRecorder) bool {
	t.Helper()
	if w.Code != http.StatusTooManyRequests {
		return false
	}
	if n, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || n < 1 {
		t.Errorf("被拦时应带 Retry-After 整数秒, 实际 %q", w.Header().Get("Retry-After"))
	}
	return true
}

// 每一组单独计, 组里的几个地址合计; 一组用光不影响别的组。
func Test限流_分组计(t *testing.T) {
	const visitor = "203.0.113.7"
	groups := [][]string{
		{"POST /api/auth/login"},
		{"POST /api/auth/register/send-code", "POST /api/auth/register"},
		{"POST /api/auth/forgot-password", "POST /api/auth/reset-password", "POST /api/auth/setup-password"},
		{"POST /api/v2/me/password/start", "POST /api/v2/me/password", "POST /api/v2/me/reauth"},
		{"GET /api/auth/oidc/start", "GET /api/auth/federation/google/start"},
	}
	h := newLimited(uniform(4))
	for _, group := range groups {
		for i := range 4 {
			var method, path string
			fmt.Sscan(group[i%len(group)], &method, &path)
			if blocked(t, send(h, method, path, visitor)) {
				t.Fatalf("%v 的第 %d 次不该被拦", group, i+1)
			}
		}
		for _, entry := range group {
			var method, path string
			fmt.Sscan(entry, &method, &path)
			if !blocked(t, send(h, method, path, visitor)) {
				t.Errorf("%s: 这一组已经用了 4 次, 应被拦", entry)
			}
		}
	}
}

// 续期、登出、第三方登录的回调、别的接口与跨域预检都不限。
func Test限流_不该限的不限(t *testing.T) {
	h := newLimited(uniform(1))
	for _, entry := range [][2]string{
		{"POST", "/api/auth/refresh"}, {"POST", "/api/auth/logout"}, {"GET", "/api/auth/sessions"},
		{"GET", "/api/auth/federation/google/callback"}, {"GET", "/api/auth/oidc/callback"},
		{"OPTIONS", "/api/auth/login"}, {"GET", "/api/auth/login"}, {"POST", "/api/auth/login-other"},
		{"GET", "/api/auth/options"}, {"GET", "/api/v2/me/sign-in"}, {"GET", "/api/v2/me/profile"},
	} {
		for range 50 {
			if blocked(t, send(h, entry[0], entry[1], "203.0.113.7")) {
				t.Fatalf("%s %s 不该被限", entry[0], entry[1])
			}
		}
	}
	send(h, "POST", "/api/auth/login", "203.0.113.7")
	if !blocked(t, send(h, "POST", "/api/auth/login", "203.0.113.7")) {
		t.Error("对照: 登录第 2 次应被拦")
	}
}

// 按来源: 不同的地址互不影响, 同一个 IPv6 /64 是一个来源; 认不出来源的不限 (不能让大家挤在一份额度里)。
func Test限流_按来源(t *testing.T) {
	h := newLimited(uniform(1))
	login := func(address string) bool { return blocked(t, send(h, "POST", "/api/auth/login", address)) }
	if login("203.0.113.1") || login("203.0.113.2") {
		t.Error("两个地址各自的第一次都不该被拦")
	}
	if !login("203.0.113.1") {
		t.Error("同一个地址的第二次应被拦")
	}
	if login("2001:db8:1:2::1") || !login("2001:db8:1:2:ffff::9") || login("2001:db8:1:3::1") {
		t.Error("IPv6 应按 /64 计")
	}
	for range 50 {
		if login("") || login("unknown") {
			t.Fatal("认不出来源的不该被限")
		}
	}
}
