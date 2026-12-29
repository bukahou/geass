package config

import (
	"os"
	"slices"
	"testing"
)

// setSwitches 设上网关无缺省值的安全开关。
func setSwitches(t *testing.T) {
	t.Helper()
	t.Setenv("GEASS_AKASHA_COOKIE_SECURE", "true")
	t.Setenv("GEASS_GATEWAY_REVOCATION_STORE", "none")
	t.Setenv("GEASS_GATEWAY_CORS_ORIGINS", "https://geass.example.com")
}

// 安全开关没有缺省值: 部署漏设任何一个都启动失败, ⛔ 不静默取弱的一边 (Cookie 不带 Secure、不查吊销)。
// 阳性对照: 都设了能通过。
func TestSecuritySwitchesMustBeExplicit(t *testing.T) {
	for _, key := range []string{"GEASS_AKASHA_COOKIE_SECURE", "GEASS_GATEWAY_REVOCATION_STORE", "GEASS_GATEWAY_CORS_ORIGINS"} {
		t.Run(key, func(t *testing.T) {
			setSwitches(t)
			if _, err := LoadConfig(); err != nil {
				t.Fatalf("全部显式设置时应通过: %v", err)
			}
			os.Unsetenv(key)
			if _, err := LoadConfig(); err == nil {
				t.Fatalf("没设 %s 应启动失败", key)
			}
		})
	}
}

// CORS 来源只接受完整的 origin 列表; "*"、带路径、缺 scheme 的写法启动时就拒绝。
func TestCORSOrigins_格式校验(t *testing.T) {
	ok := []string{
		"https://geass.example.com",
		"https://geass.example.com, https://cc.example.com",
		"http://localhost:3000,http://localhost:3100",
	}
	for _, v := range ok {
		setSwitches(t)
		t.Setenv("GEASS_GATEWAY_CORS_ORIGINS", v)
		cfg, err := LoadConfig()
		if err != nil {
			t.Fatalf("%q 应通过: %v", v, err)
		}
		if len(cfg.CORSOrigins()) == 0 {
			t.Fatalf("%q 解析后为空", v)
		}
	}
	bad := []string{"*", "geass.example.com", "https://geass.example.com/", "https://geass.example.com/path", "ftp://x.example.com", " , "}
	for _, v := range bad {
		setSwitches(t)
		t.Setenv("GEASS_GATEWAY_CORS_ORIGINS", v)
		if _, err := LoadConfig(); err == nil {
			t.Fatalf("%q 应拒绝", v)
		}
	}
}

// 测试接口默认关; 写错的值启动失败, 不静默当成关或开。
func TestTestRoutesEnabled_默认关(t *testing.T) {
	const key = "GEASS_GATEWAY_TEST_ROUTES_ENABLED"
	setSwitches(t)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TestRoutesEnabled {
		t.Error("没设时应为关")
	}
	t.Setenv(key, "true")
	if cfg, err = LoadConfig(); err != nil || !cfg.TestRoutesEnabled {
		t.Errorf("设 true 应打开, 实际 %v, 错误 %v", cfg.TestRoutesEnabled, err)
	}
	t.Setenv(key, "开")
	if _, err = LoadConfig(); err == nil {
		t.Error("不认识的值应启动失败")
	}
}

// 免登录的登录接口跟着代码走: 部署里还写着旧的那几条时, 新加的照样放行; 配置只能另外加, 减不掉。
func TestPublicPaths_跟着代码走(t *testing.T) {
	setSwitches(t)
	t.Setenv("GEASS_GATEWAY_REST_PUBLIC_PATHS", "/api/auth/login, /api/extra")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.RESTPublicPathList()
	for _, path := range []string{"/api/auth/login", "/api/auth/setup-password", "/api/auth/options", "/api/auth/refresh", "/api/extra"} {
		if !slices.Contains(got, path) {
			t.Errorf("%s 没有放行: %v", path, got)
		}
	}
	for _, path := range []string{"/api/auth/sessions", "/api/v2/me/password", "/api/v2/me/reauth"} {
		if slices.Contains(got, path) {
			t.Errorf("%s 不该免登录", path)
		}
	}
}
