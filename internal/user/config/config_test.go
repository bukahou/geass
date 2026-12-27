package config

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/user/service"
)

// setRequiredEnv 提供 LoadConfig 的必填项。
//
// ⚠️ 为什么必须显式设: DBDSN 标了 `required` (凭证类配置无默认值, 见全局纪律)。
// 开发机的 shell 会自动加载 config 仓的 env 文件, 所以【本地不设也能过】——
// 而 CI 是干净环境, 不设就必然失败。测试若依赖环境变量, 就变成了
// "在我机器上是绿的"。本函数把依赖显式化, 让测试在任何机器上行为一致。
func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GEASS_USER_DB_DSN", "user:pass@tcp(127.0.0.1:3306)/testdb?parseTime=true")
	// 批次四: 验证码 pepper 也是凭证, required
	t.Setenv("GEASS_USER_VERIFICATION_PEPPER", "test-pepper-at-least-16-bytes")
	// 安全开关无缺省值, 每个部署 (包括测试) 显式设
	t.Setenv("GEASS_USER_BREACH_CHECKER", "noop")
	t.Setenv("GEASS_USER_REVOCATION_STORE", "none")
	t.Setenv("GEASS_USER_PERM_CACHE", "none")
}

// GEASS_USER_REDIS_SENTINEL_ADDRS 必须按逗号切成多个地址。
//
// 注: caarlos0/env 对切片本就默认逗号分隔, 故本测试锁的是【字段类型与 env 名不被改坏】,
// 而非 envSeparator 标签本身 —— 去掉那个标签行为不变(已实测)。
// 地址内容的清洗(空白/空项)由 verification.TestSanitizeAddrs 覆盖, 那里才是真正的
// 静默失败点。
func TestSentinelAddrsSplitByComma(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("GEASS_USER_REDIS_SENTINEL_ADDRS",
		"redis-sentinel-0.redis-sentinel.redis.svc:26379,"+
			"redis-sentinel-1.redis-sentinel.redis.svc:26379,"+
			"redis-sentinel-2.redis-sentinel.redis.svc:26379")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}

	if len(cfg.RedisSentinelAddrs) != 3 {
		t.Fatalf("应切成 3 个地址, 实际 %d 个: %#v —— 整串被当成单个地址时, "+
			"go-redis 不会报配置错误而是反复重试, 表现为注册随机失败",
			len(cfg.RedisSentinelAddrs), cfg.RedisSentinelAddrs)
	}
	for i, got := range cfg.RedisSentinelAddrs {
		want := "redis-sentinel-" + string(rune('0'+i)) + ".redis-sentinel.redis.svc:26379"
		if got != want {
			t.Errorf("第 %d 个地址: 期望 %q, 实际 %q", i, want, got)
		}
	}
}

// 未设置该变量时应为空切片, 且 NewRedisSentinelStore 会据此拒绝构造
// (见 verification.TestNewRedisSentinelStoreRejectsBadArgs)。
func TestSentinelAddrsEmptyWhenUnset(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("GEASS_USER_REDIS_SENTINEL_ADDRS", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if len(cfg.RedisSentinelAddrs) != 0 {
		t.Errorf("未配置时应为空, 实际 %#v", cfg.RedisSentinelAddrs)
	}
}

// 批次四: 验证码 pepper 是凭证, ⛔ 无默认值且必填 —— 漏配要启动即炸, 而不是用一个
// 写死在代码里的 pepper 悄悄跑起来 (那等于 pepper 在 git 里)。
func TestVerificationPepperRequired(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("GEASS_USER_VERIFICATION_PEPPER", "")
	os.Unsetenv("GEASS_USER_VERIFICATION_PEPPER")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("⛔ 缺 GEASS_USER_VERIFICATION_PEPPER 竟然加载成功 —— 凭证类配置必须 required")
	}
	// Sentinel 相关项仍要有可用默认值, 不会因为漏配而在本地炸掉。
	setRequiredEnv(t)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if cfg.RedisMasterName == "" {
		t.Error("RedisMasterName 应有默认值, 否则 Sentinel 模式漏配时错误信息不直观")
	}
}

// 安全开关没有缺省值: 部署漏设任何一个都启动失败, ⛔ 不静默取弱的一边。
// 阳性对照: 三个都设了能通过 (setRequiredEnv)。
func TestSecuritySwitchesMustBeExplicit(t *testing.T) {
	for _, key := range []string{"GEASS_USER_BREACH_CHECKER", "GEASS_USER_REVOCATION_STORE", "GEASS_USER_PERM_CACHE"} {
		t.Run(key, func(t *testing.T) {
			setRequiredEnv(t)
			if _, err := LoadConfig(); err != nil {
				t.Fatalf("全部显式设置时应通过: %v", err)
			}
			os.Unsetenv(key)
			if _, err := LoadConfig(); err == nil {
				t.Fatalf("没设 %s 应启动失败", key)
			}
			t.Setenv(key, "")
			if _, err := LoadConfig(); err == nil {
				t.Fatalf("%s 设成空串应启动失败", key)
			}
		})
	}
}

// 各表保留期不得短于 24 小时: 登录失败计数短于退避窗口等于替攻击者重置计数。
// 阳性对照: 缺省值 (30 天 / 180 天) 通过。
func TestRetentionMustBeAtLeastADay(t *testing.T) {
	setRequiredEnv(t)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("缺省保留期应通过: %v", err)
	}
	if cfg.RetentionFailures != 720*time.Hour || cfg.RetentionLogins != 4320*time.Hour {
		t.Fatalf("缺省保留期不对: failures=%s logins=%s", cfg.RetentionFailures, cfg.RetentionLogins)
	}
	for _, key := range []string{
		"GEASS_USER_RETENTION_FAILURES", "GEASS_USER_RETENTION_VERIFICATIONS",
		"GEASS_USER_RETENTION_SESSIONS", "GEASS_USER_RETENTION_LOGINS",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "1h")
			if _, err := LoadConfig(); err == nil {
				t.Fatalf("%s=1h 应拒绝", key)
			}
		})
	}
	// 寄信记录不能短于后台看的天数
	if want := service.MailReportWindow; cfg.RetentionMail != 720*time.Hour || minMailRetention != want {
		t.Errorf("寄信记录: 缺省 %s, 下限 %s, 后台看 %s", cfg.RetentionMail, minMailRetention, want)
	}
	for value, ok := range map[string]bool{"168h": true, "167h": false} {
		t.Setenv("GEASS_USER_RETENTION_MAIL", value)
		if _, err := LoadConfig(); (err == nil) != ok {
			t.Errorf("GEASS_USER_RETENTION_MAIL=%s: %v", value, err)
		}
	}
}

// 有效期写成 0 或负数时启动失败, ⛔ 不静默换成默认值; 阳性对照: 不设时用默认值。
func TestTokenTTLMustBePositive(t *testing.T) {
	setRequiredEnv(t)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("不设有效期应能启动: %v", err)
	}
	if cfg.AccessTokenTTLSeconds <= 0 || cfg.RefreshTokenTTLSeconds <= 0 {
		t.Errorf("默认值应大于 0: access %d, refresh %d", cfg.AccessTokenTTLSeconds, cfg.RefreshTokenTTLSeconds)
	}
	for _, name := range []string{"GEASS_USER_ACCESS_TTL", "GEASS_USER_REFRESH_TTL"} {
		for _, value := range []string{"0", "-1"} {
			t.Run(name+"="+value, func(t *testing.T) {
				t.Setenv(name, value)
				if _, err := LoadConfig(); err == nil {
					t.Error("应启动失败")
				}
			})
		}
	}
}

// 重用宽限: 缺省 60 秒, 可以关掉; 写成负数、过长、认不出的格式时启动失败。
func TestReuseGraceIsBounded(t *testing.T) {
	const name = "GEASS_USER_REFRESH_REUSE_GRACE"
	setRequiredEnv(t)
	for value, want := range map[string]time.Duration{"": time.Minute, "0s": 0, "30s": 30 * time.Second, "2m": 2 * time.Minute} {
		if value != "" {
			t.Setenv(name, value)
		}
		cfg, err := LoadConfig()
		if err != nil || cfg.RefreshReuseGrace != want {
			t.Errorf("%q: 应是 %v, 实际 %v (err=%v)", value, want, cfg.RefreshReuseGrace, err)
		}
		if value != "" {
			os.Unsetenv(name)
		}
	}
	for _, value := range []string{"-1s", "121s", "24h", "60"} {
		t.Setenv(name, value)
		if _, err := LoadConfig(); err == nil {
			t.Errorf("%q 应启动失败", value)
		}
	}
}

// socialLoginEnv 第三方登录的五项, 值都是合法的。
func socialLoginEnv() map[string]string {
	return map[string]string{
		"GEASS_USER_PUBLIC_URL":           "https://api.example.test",
		"GEASS_USER_FRONTEND_BASE_URL":    "https://web.example.test",
		"GEASS_USER_GOOGLE_CLIENT_ID":     "test-client-id",
		"GEASS_USER_GOOGLE_CLIENT_SECRET": "test-client-secret-value",
		"GEASS_USER_AUTH_ROOT_SECRET":     "test-root-secret-0123456789abcdef",
	}
}

func setSocialLoginEnv(t *testing.T, values map[string]string) {
	t.Helper()
	setRequiredEnv(t)
	for name := range socialLoginEnv() {
		t.Setenv(name, values[name])
	}
}

// 五项都不配、都配齐都能启动; 没配 Google 客户端时, 其余几项先放着也不算配了一半。
func TestSocialLogin_不配与配齐都能启动(t *testing.T) {
	setSocialLoginEnv(t, nil)
	if cfg, err := LoadConfig(); err != nil || cfg.SocialLoginConfigured() {
		t.Errorf("都不配: 开了 %v, %v", cfg.SocialLoginConfigured(), err)
	}
	setSocialLoginEnv(t, socialLoginEnv())
	if cfg, err := LoadConfig(); err != nil || !cfg.SocialLoginConfigured() {
		t.Errorf("配齐: 开了 %v, %v", cfg.SocialLoginConfigured(), err)
	}
	early := socialLoginEnv()
	delete(early, "GEASS_USER_GOOGLE_CLIENT_ID")
	delete(early, "GEASS_USER_GOOGLE_CLIENT_SECRET")
	setSocialLoginEnv(t, early)
	if cfg, err := LoadConfig(); err != nil || cfg.SocialLoginConfigured() {
		t.Errorf("只差 Google 客户端: 开了 %v, %v", cfg.SocialLoginConfigured(), err)
	}
}

// 配了一半拒绝启动, 并说清缺哪个; 报错里不能带出已经配了的密钥。
func TestSocialLogin_缺一项就起不来(t *testing.T) {
	for missing := range socialLoginEnv() {
		t.Run(missing, func(t *testing.T) {
			values := socialLoginEnv()
			delete(values, missing)
			setSocialLoginEnv(t, values)
			_, err := LoadConfig()
			if err == nil {
				t.Fatalf("缺 %s 却启动了", missing)
			}
			if !strings.Contains(err.Error(), missing) {
				t.Errorf("报错没说缺哪个: %v", err)
			}
			for name, value := range values {
				if strings.Contains(name, "SECRET") && strings.Contains(err.Error(), value) {
					t.Errorf("报错里带出了 %s 的值", name)
				}
				if strings.Contains(err.Error(), name) {
					t.Errorf("%s 配了, 报错却说它缺", name)
				}
			}
		})
	}
}

// 给了但写错的也起不来。
func TestSocialLogin_写错就起不来(t *testing.T) {
	for label, override := range map[string][2]string{
		"根密钥太短":     {"GEASS_USER_AUTH_ROOT_SECRET", "only-thirty-one-bytes-0123456789"[:31]},
		"接口地址带路径":   {"GEASS_USER_PUBLIC_URL", "https://api.example.test/api"},
		"接口地址没写协议":  {"GEASS_USER_PUBLIC_URL", "api.example.test"},
		"前端地址带查询串":  {"GEASS_USER_FRONTEND_BASE_URL", "https://web.example.test?x=1"},
		"前端地址是相对地址": {"GEASS_USER_FRONTEND_BASE_URL", "/"},
	} {
		t.Run(label, func(t *testing.T) {
			values := socialLoginEnv()
			values[override[0]] = override[1]
			setSocialLoginEnv(t, values)
			if _, err := LoadConfig(); err == nil {
				t.Errorf("%s=%q 被接受了", override[0], override[1])
			}
		})
	}
}

// 信头图片是收信的人从公网取的: 只收完整的 https 地址, 写错时启动就失败。
func TestLoadConfig_信头图片(t *testing.T) {
	for value, ok := range map[string]bool{
		"": true, "https://img.example.test/mail/header.jpg": true,
		"http://img.example.test/a.jpg": false, "/mail/header.jpg": false, "img.example.test/a.jpg": false, "https://": false, "javascript:alert(1)": false,
	} {
		setRequiredEnv(t)
		t.Setenv("GEASS_USER_MAIL_HEADER_IMAGE", value)
		cfg, err := LoadConfig()
		if (err == nil) != ok || (ok && cfg.MailHeaderImage != value) {
			t.Errorf("%q: 期望能用 = %v, 得到 %v", value, ok, err)
		}
	}
}

// 每小时全站最多寄几封: 不写就是 60; 0 与负数在内核里是「用缺省的 1000」与「不限」, 所以拒绝启动。
func TestMailHourlyLimit(t *testing.T) {
	setRequiredEnv(t)
	if cfg, err := LoadConfig(); err != nil || cfg.MailHourlyLimit != 60 {
		t.Fatalf("缺省应是 60, 得到 %d %v", cfg.MailHourlyLimit, err)
	}
	for value, want := range map[string]int{"5": 5, "": 60, "0": 0, "-1": 0, "many": 0} {
		t.Setenv("GEASS_USER_MAIL_HOURLY_LIMIT", value)
		cfg, err := LoadConfig()
		if (err == nil) != (want > 0) || (err == nil && cfg.MailHourlyLimit != want) {
			t.Errorf("%q: 得到 %d %v", value, cfg.MailHourlyLimit, err)
		}
	}
}
