package gateway

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bukahou/geass/internal/gateway/authlimit"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/config"
	"github.com/bukahou/geass/internal/gateway/middleware"
)

func defaultConfig(t *testing.T) config.Config {
	t.Helper()
	t.Setenv("GEASS_AKASHA_COOKIE_SECURE", "true")
	t.Setenv("GEASS_GATEWAY_REVOCATION_STORE", "none")
	t.Setenv("GEASS_GATEWAY_CORS_ORIGINS", "https://web.example.com")
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// 按 cmd/gateway 的次序装: CORS → 限频率 → 登录接口; 登录接口换成只数次数的。
func newLoginEntry(cfg config.Config, reached *int) http.Handler {
	NewBFFHandler(&client.UserClients{}, nil, slog.Default()) // 装出统一的错误出口
	counting := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { *reached++; w.WriteHeader(http.StatusOK) })
	return middleware.NewCORS(cfg.CORSOrigins())(authlimit.Middleware(cfg.AuthQuotas(), ErrorWriters().WriteError)(counting))
}

func postLogin(h http.Handler) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"a","password":"b"}`))
	r.Header.Set("CF-Connecting-IP", "203.0.113.7")
	r.Header.Set("Origin", "https://web.example.com")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// 一秒里发 100 次登录: 很快得到 429, 形状与别的错误相同, 浏览器读得到 Retry-After。
func Test登录限频率_一秒一百次(t *testing.T) {
	cfg := defaultConfig(t)
	synctest.Test(t, func(t *testing.T) {
		reached := 0
		h := newLoginEntry(cfg, &reached)
		var rejected *httptest.ResponseRecorder
		for range 100 {
			if w := postLogin(h); w.Code == http.StatusTooManyRequests && rejected == nil {
				rejected = w
			}
			time.Sleep(10 * time.Millisecond)
		}
		if rejected == nil || reached > 65 {
			t.Fatalf("应很快被拦, 实际走到登录的有 %d 次", reached)
		}
		if got := rejected.Body.String(); !strings.Contains(got, `"code":"too_many_requests"`) || !strings.Contains(got, `"message":"操作太频繁`) {
			t.Errorf("回答的形状不对: %s", got)
		}
		h2 := rejected.Header()
		if h2.Get("Retry-After") == "" || !strings.Contains(h2.Get("Access-Control-Expose-Headers"), "Retry-After") || h2.Get("Access-Control-Allow-Origin") == "" {
			t.Errorf("浏览器读不到 Retry-After: %v", h2)
		}
	})
}

// 40 个账号从同一个地址、75 秒内各登录一次 (含一上来就同时到的): 一次都不拦。
func Test登录限频率_四十个账号七十五秒(t *testing.T) {
	cfg := defaultConfig(t)
	for name, gap := range map[string]time.Duration{"均匀散开": 75 * time.Second / 40, "同时到": 0} {
		synctest.Test(t, func(t *testing.T) {
			reached := 0
			h := newLoginEntry(cfg, &reached)
			for i := range 40 {
				if w := postLogin(h); w.Code != http.StatusOK {
					t.Errorf("%s: 第 %d 个账号被拦了 (%d)", name, i+1, w.Code)
				}
				time.Sleep(gap)
			}
			if reached != 40 {
				t.Errorf("%s: 走到登录的只有 %d 次", name, reached)
			}
		})
	}
}
