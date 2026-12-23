package config

import "testing"

// 搜索限流不配时用默认值; 写错 (0、负数、不是数字) 必须启动失败, 不能静默换成默认值或关掉。
func TestSearchLimit_默认值与写错(t *testing.T) {
	setSwitches(t)
	cfg, err := LoadConfig()
	if err != nil || cfg.SearchPerMinute <= 0 || cfg.SearchBurst <= 0 {
		t.Fatalf("不配也要能启动且有默认值, 实际 %d / %d err=%v", cfg.SearchPerMinute, cfg.SearchBurst, err)
	}
	for _, name := range []string{"GEASS_GATEWAY_SEARCH_PER_MINUTE", "GEASS_GATEWAY_SEARCH_BURST"} {
		for _, value := range []string{"0", "-1", "abc", "1.5"} {
			t.Run(name+"="+value, func(t *testing.T) {
				t.Setenv(name, value)
				if _, err := LoadConfig(); err == nil {
					t.Error("应启动失败")
				}
			})
		}
		t.Run(name+"=30", func(t *testing.T) {
			t.Setenv(name, "30")
			if cfg, err := LoadConfig(); err != nil || (cfg.SearchPerMinute != 30 && cfg.SearchBurst != 30) {
				t.Errorf("对照: 正常的数应生效, 实际 %d / %d err=%v", cfg.SearchPerMinute, cfg.SearchBurst, err)
			}
		})
	}
}
