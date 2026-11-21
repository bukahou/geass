package config

import (
	"os"
	"testing"
)

// setSwitches 设上网关无缺省值的安全开关。
func setSwitches(t *testing.T) {
	t.Helper()
	t.Setenv("GEASS_AKASHA_COOKIE_SECURE", "true")
	t.Setenv("GEASS_GATEWAY_REVOCATION_STORE", "none")
}

// 安全开关没有缺省值: 部署漏设任何一个都启动失败, ⛔ 不静默取弱的一边 (Cookie 不带 Secure、不查吊销)。
// 阳性对照: 都设了能通过。
func TestSecuritySwitchesMustBeExplicit(t *testing.T) {
	for _, key := range []string{"GEASS_AKASHA_COOKIE_SECURE", "GEASS_GATEWAY_REVOCATION_STORE"} {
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
