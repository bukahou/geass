package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// 可选登录的前缀 (响应随身份不同): 一律 Cache-Control: private, no-store —— 包括下游报错与中间件拒绝的响应。
// 阳性对照: 前缀外的路径不加; 只是文本前缀相同 (不在路径段边界上) 的也不加。
func TestNoStore_可选登录前缀一律不缓存(t *testing.T) {
	prefixes := []string{"/api/v2/browse", "/api/v2/detail", "/api/v2/search"}
	h := NewNoStoreForPrefixes(prefixes)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/detail/anime/404" {
			http.Error(w, "nope", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	for path, want := range map[string]string{
		"/api/v2/browse/anime":     "private, no-store",
		"/api/v2/browse":           "private, no-store",
		"/api/v2/detail/anime/1":   "private, no-store",
		"/api/v2/detail/anime/404": "private, no-store",
		"/api/v2/search":           "private, no-store",
		"/api/v2/me/profile":       "",
		"/api/v2/browsex":          "",
		"/api/anime/query":         "",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control 应为 %q, 实际 %q", path, want, got)
		}
	}
}
