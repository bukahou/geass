package config

import (
	"testing"

	"github.com/bukahou/geass/internal/gateway/contractcheck"
)

// 没设时只记日志; 三档之外的写法启动失败。
func TestContractCheckMode(t *testing.T) {
	setSwitches(t)
	cfg, err := LoadConfig()
	if err != nil || cfg.ContractCheck != contractcheck.ModeLog {
		t.Fatalf("没设时应是 log: %q %v", cfg.ContractCheck, err)
	}
	for _, mode := range []contractcheck.Mode{contractcheck.ModeOff, contractcheck.ModeLog, contractcheck.ModeEnforce} {
		t.Setenv("GEASS_GATEWAY_CONTRACT_CHECK", string(mode))
		if cfg, err := LoadConfig(); err != nil || cfg.ContractCheck != mode {
			t.Errorf("%s: 得到 %q %v", mode, cfg.ContractCheck, err)
		}
	}
	for _, bad := range []string{"on", "true", "Enforce", "enforced"} {
		t.Setenv("GEASS_GATEWAY_CONTRACT_CHECK", bad)
		if _, err := LoadConfig(); err == nil {
			t.Errorf("%q 应启动失败", bad)
		}
	}
}
