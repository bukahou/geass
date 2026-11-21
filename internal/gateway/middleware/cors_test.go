package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// 只给允许名单里的前端回 Access-Control-Allow-Origin; 别的站点拿不到 (阳性对照: 名单内的拿得到)。
func TestCORS_只放行名单内的来源(t *testing.T) {
	h := NewCORS([]string{"https://geass.example.com"})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	for _, tc := range []struct {
		origin string
		want   string
	}{
		{"https://geass.example.com", "https://geass.example.com"},
		{"https://evil.example", ""},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/v2/browse/today", nil)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != tc.want {
			t.Fatalf("Origin %s: Access-Control-Allow-Origin = %q, 期望 %q", tc.origin, got, tc.want)
		}
	}
}
