package config

import (
	"testing"

	"github.com/bukahou/geass/internal/gateway/account"
)

// 第三方登录走哪条: 没设时走原来那条; 写错启动失败, 不悄悄取某一条。
func TestSocialLoginMode(t *testing.T) {
	setSwitches(t)
	cfg, err := LoadConfig()
	if err != nil || cfg.SocialLogin != account.SocialLoginAkasha {
		t.Fatalf("没设时应走 akasha: %q %v", cfg.SocialLogin, err)
	}
	for _, mode := range []account.SocialLoginMode{account.SocialLoginAkasha, account.SocialLoginKernel} {
		t.Setenv("GEASS_GATEWAY_SOCIAL_LOGIN", string(mode))
		if cfg, err := LoadConfig(); err != nil || cfg.SocialLogin != mode {
			t.Errorf("%s: 得到 %q %v", mode, cfg.SocialLogin, err)
		}
	}
	for _, bad := range []string{"google", "Kernel", "kernel ", "true"} {
		t.Setenv("GEASS_GATEWAY_SOCIAL_LOGIN", bad)
		if _, err := LoadConfig(); err == nil {
			t.Errorf("%q 应启动失败", bad)
		}
	}
}
