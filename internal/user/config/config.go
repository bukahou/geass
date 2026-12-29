// Package config 是 user 服务的运行时配置加载。
//
// 配置项多于其他服务, 因为含:
//   - DB / 端口 (基础)
//   - AuthGRPCURL (调 auth.Sign)
//   - Mailer + SMTP* + FrontendURL (邮件发送)
//   - Token TTL (access / refresh)
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/federation"
	"github.com/caarlos0/env/v11"
)

type Config struct {
	// ========== 基础 ==========
	GRPCPort   string `env:"GEASS_USER_GRPC_PORT"   envDefault:":9001"`
	DBDSN      string `env:"GEASS_USER_DB_DSN,required"`
	ServerKind string `env:"GEASS_USER_SERVER_KIND" envDefault:"nethttp"`

	// ========== auth 服务 (Mode B 必需) ==========
	AuthGRPCURL string `env:"GEASS_AUTH_GRPC_URL" envDefault:"http://localhost:9000"`

	// ========== Token TTL ==========
	// 两种令牌的有效期 (秒), 必须大于 0。⭐ 默认值只在这里: auth 与本服务内部都不再兜底。
	// AccessTokenTTL: 短 token, 默认 1h
	// RefreshTokenTTL: 长 token, 默认 30d
	AccessTokenTTLSeconds  int64 `env:"GEASS_USER_ACCESS_TTL"  envDefault:"3600"`
	RefreshTokenTTLSeconds int64 `env:"GEASS_USER_REFRESH_TTL" envDefault:"2592000"`

	// RefreshReuseGrace 刚被换下的 refresh 在这段时间内再来, 重新发一把而不判重放; 0 = 关掉。
	// 要盖过客户端等回答的时限加上重试的间隔, ⛔ 也不要更长: 越长, 重放检测越迟钝。
	RefreshReuseGrace time.Duration `env:"GEASS_USER_REFRESH_REUSE_GRACE" envDefault:"60s"`

	// ========== 验证码 (存身份内核的表 idp_local_codes) ==========
	//
	// VerificationPepper 6 位码的 HMAC-SHA256 密钥。⛔ 凭证: 无默认值, 必填。
	// 10^6 的码在库泄漏时裸哈希秒破; pepper 在 K8s Secret 不在库里。
	// ⚠️ 轮换它 = 在途验证码全部作废 (10 分钟窗口), 挑没人在注册/找回时做。
	VerificationPepper string `env:"GEASS_USER_VERIFICATION_PEPPER,required"`

	// ========== Redis (权限缓存 / 吊销纪元共用) ==========
	// RedisURL: 单实例 Redis, 格式 "redis://:password@host:port/db"
	RedisURL string `env:"GEASS_USER_REDIS_URL" envDefault:"redis://localhost:6379/0"`

	// 以下两项仅 Sentinel 模式时用。
	// RedisMasterName 必须与 sentinel.conf 里 `sentinel monitor <name>` 的名字一致,
	// 写错不会启动失败, 而是 Sentinel 答"不认识这个 master"→ 连接超时, 故显式标注。
	RedisMasterName string `env:"GEASS_USER_REDIS_MASTER_NAME" envDefault:"geass-redis"`
	// RedisSentinelAddrs: 逗号分隔的 sentinel 地址表, 如 "host-0:26379,host-1:26379"。
	// 要给全部 sentinel 而非单个 —— 只给一个就把它变成了新的单点。
	RedisSentinelAddrs []string `env:"GEASS_USER_REDIS_SENTINEL_ADDRS" envSeparator:","`
	// RedisDB: Sentinel 模式下的逻辑库号 (URL 模式里由 URL 自带)
	RedisDB int `env:"GEASS_USER_REDIS_DB" envDefault:"0"`

	// ========== 泄露口令检查 (§14) ==========
	//
	// 命中泄露库只警告、照样放行。生产用在线实现 (pwned)。
	//
	// ⛔ 改回 noop 的症状是"永远不再有泄露警告", 与"所有人的口令都很好"完全无法区分;
	// 当前用的是哪一个看启动日志 (event=localaccount.breach_checker)。
	//
	//	"noop"   不检查
	//	"pwned"  在线 HIBP Range API (k-anonymity, 只发 SHA-1 前 5 位)
	//	"local"  离线数据集, 需同时配 BreachDataPath
	//
	// ⛔ 无缺省值: 安全开关取哪一边由每个部署显式决定 (本地值在 geass.env), 缺了启动失败。
	BreachChecker string `env:"GEASS_USER_BREACH_CHECKER,required,notEmpty"`

	// BreachDataPath 离线数据集路径 (仅 BreachChecker=local 时用)。
	BreachDataPath string `env:"GEASS_USER_BREACH_DATA_PATH"`

	// ========== 吊销纪元 (批次三 D1) ==========
	//
	// ⚠️ user 侧【写】纪元(改密/封禁/全部登出), gateway 侧【读】。
	// ⛔ 两侧的 Redis 与 key 前缀必须完全一致 —— 一边写一边读不到,
	// 症状是"吊销永远不生效", 而两边各自看都健康。
	//
	//	"none" / "redis" / "redis-sentinel"  (⛔ 无缺省值, 每个部署显式设)
	RevocationStore string `env:"GEASS_USER_REVOCATION_STORE,required,notEmpty"`

	// ⚠️ 与 gateway 的同名变量【共用一个环境变量名】(无服务前缀),
	// 就是为了让"两侧必须一致"这件事在配置层面【难以写错】。
	RevocationKeyPrefix string `env:"GEASS_REVOCATION_KEY_PREFIX" envDefault:"geass:revoke:"`

	// PermCache 权限缓存开关。
	//
	// ⚠️ 该缓存的代码与设计论证(见 service/permission_cache.go)一直都在,
	// 但 cmd/user/main.go 从未给 Deps.PermCache 赋值 → 恒为 nil →
	// ⛔ 整段设计【适用于零行代码】, 一直走的是"每次查库"。
	// 批次三接 Redis 时一并接上。
	//
	//	"none" (每次查库) / "redis" / "redis-sentinel"  (⛔ 无缺省值, 每个部署显式设)
	PermCache string `env:"GEASS_USER_PERM_CACHE,required,notEmpty"`

	// ========== 邮件 ==========
	// Mailer: "smtp" (默认, 真发邮件) / "noop" (console 输出, 本地开发用)
	Mailer string `env:"GEASS_USER_MAILER" envDefault:"smtp"`

	// SMTP* 仅 Mailer=smtp 时必填
	SMTPHost     string `env:"GEASS_SMTP_HOST"     envDefault:"smtp.gmail.com"`
	SMTPPort     int    `env:"GEASS_SMTP_PORT"     envDefault:"587"`
	SMTPUsername string `env:"GEASS_SMTP_USERNAME"`
	SMTPPassword string `env:"GEASS_SMTP_PASSWORD"`
	SMTPFrom     string `env:"GEASS_SMTP_FROM"     envDefault:"Geass <noreply@bukahou.com>"`
	// MailHourlyLimit 注册与换邮箱每小时全站合计最多寄几封验证码的信, 必须大于 0。到了上限, 这一小时里再要验证码的人都会看到「太频繁, 稍后再试」。
	// 找回密码、登录着的人改密码不归它管 (上限写在 identitykernel 的 mailQuota)。
	MailHourlyLimit int `env:"GEASS_USER_MAIL_HOURLY_LIMIT" envDefault:"60"`
	// MailContact 信里「请联系管理员」后面写的邮箱; 不给就只写「请联系管理员」
	MailContact string `env:"GEASS_USER_MAIL_CONTACT"`
	// MailHeaderImage 信头背景图的完整地址 (收信的人从公网取, 只能是 https); 不给就是纯深色
	MailHeaderImage string `env:"GEASS_USER_MAIL_HEADER_IMAGE"`

	// ========== 注册准入 ==========
	// RegisterAdmission 决定【谁能建号】—— 自助注册与联邦 JIT 建号共用。
	//
	// 取值: "all" (谁都能注册) / "none" (关闭建号) /
	//       "domains:a.com,b.com" (仅这些邮箱域名)
	//
	// ⚠️ 默认值刻意是 "all" —— 它必须与【本服务当前的实际行为】一致。
	// 引入一个安全开关时把默认值定成比现状更严, 等于让一次纯粹的重构
	// 顺手改变生产行为; 那种改动应当是一次显式的、单独的决定。
	// ⛔ 所以这里的 "all" 不是「推荐值」, 只是「现状」。
	RegisterAdmission string `env:"GEASS_USER_REGISTER_ADMISSION" envDefault:"all"`

	// ========== 第三方登录 (身份内核, 直连 Google) ==========
	//
	// 都不是必填。配了 Google 客户端就开, 这时五项都要有, 缺哪个拒绝启动并说明 (见 validateSocialLogin);
	// 没配 Google 客户端 = 不开, 其余几项可以先放着。
	//
	// PublicURL 浏览器看到的接口地址 (网关的对外地址, 不带路径), ⛔ 不是本服务自己的:
	// 在 Google 登记的回调地址是 <它>/api/auth/federation/google/callback, 要逐字一致。
	PublicURL string `env:"GEASS_USER_PUBLIC_URL"`
	// FrontendBaseURL 登录结束后把浏览器送回哪个网站; 信里的按钮也指向它 (没配时信里没有按钮与链接)。⚠️ 必须与用户实际访问的站点同源: 令牌存在浏览器按源隔离的地方,
	// 差一个子域, 登录完回到主站仍是没登录。
	FrontendBaseURL    string `env:"GEASS_USER_FRONTEND_BASE_URL"`
	GoogleClientID     string `env:"GEASS_USER_GOOGLE_CLIENT_ID"`
	GoogleClientSecret string `env:"GEASS_USER_GOOGLE_CLIENT_SECRET"`
	// AuthRootSecret 登录相关密钥的根, 至少 32 字节的随机值; 各用途的密钥由它派生。每个环境一份, 多个副本相同。
	AuthRootSecret string `env:"GEASS_USER_AUTH_ROOT_SECRET"`

	// ========== 定期清理 (只增不减的表要有上限) ==========
	//
	// 由进程内的清理器按 RetentionInterval 跑 (见 internal/user/retention)。
	// 保留期至少 24 小时 (LoadConfig 校验): 登录失败计数的保留期必须显著长于最长退避窗口,
	// 否则清理等于替攻击者重置计数; 其余表太短会让用户刚看到的记录消失。
	RetentionInterval      time.Duration `env:"GEASS_USER_RETENTION_INTERVAL"      envDefault:"6h"`
	RetentionFailures      time.Duration `env:"GEASS_USER_RETENTION_FAILURES"      envDefault:"720h"`
	RetentionVerifications time.Duration `env:"GEASS_USER_RETENTION_VERIFICATIONS" envDefault:"720h"`
	RetentionSessions      time.Duration `env:"GEASS_USER_RETENTION_SESSIONS"      envDefault:"720h"`
	// 登录历史用户在「登录记录」页看得到, 保留期单独定
	RetentionLogins time.Duration `env:"GEASS_USER_RETENTION_LOGINS" envDefault:"4320h"`
	// 寄信的记录: 后台说「近 7 天」寄出几封, 不能比那短
	RetentionMail time.Duration `env:"GEASS_USER_RETENTION_MAIL" envDefault:"720h"`
}

// maxReuseGrace 重用宽限的上限: 再长就等于没有重放检测。
const maxReuseGrace = 2 * time.Minute

// minRetention 是各表保留期的下限。
const minRetention = 24 * time.Hour

// minMailRetention 寄信记录的下限, 与后台看的天数相同 (service.MailReportWindow)。
const minMailRetention = 7 * 24 * time.Hour

func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 user 配置失败: %w", err)
	}
	if cfg.AccessTokenTTLSeconds <= 0 || cfg.RefreshTokenTTLSeconds <= 0 {
		return cfg, fmt.Errorf("GEASS_USER_ACCESS_TTL (%d) 与 GEASS_USER_REFRESH_TTL (%d) 必须大于 0",
			cfg.AccessTokenTTLSeconds, cfg.RefreshTokenTTLSeconds)
	}
	if cfg.RefreshReuseGrace < 0 || cfg.RefreshReuseGrace > maxReuseGrace {
		return cfg, fmt.Errorf("GEASS_USER_REFRESH_REUSE_GRACE (%s) 必须在 0 到 %s 之间", cfg.RefreshReuseGrace, maxReuseGrace)
	}
	for name, keep := range map[string]time.Duration{
		"GEASS_USER_RETENTION_FAILURES":      cfg.RetentionFailures,
		"GEASS_USER_RETENTION_VERIFICATIONS": cfg.RetentionVerifications,
		"GEASS_USER_RETENTION_SESSIONS":      cfg.RetentionSessions,
		"GEASS_USER_RETENTION_LOGINS":        cfg.RetentionLogins,
	} {
		if keep < minRetention {
			return cfg, fmt.Errorf("%s (%s) 短于 %s", name, keep, minRetention)
		}
	}
	if cfg.RetentionMail < minMailRetention {
		return cfg, fmt.Errorf("GEASS_USER_RETENTION_MAIL (%s) 短于 %s: 后台的「近 7 天」会数少", cfg.RetentionMail, minMailRetention)
	}
	if cfg.MailHourlyLimit <= 0 {
		return cfg, fmt.Errorf("GEASS_USER_MAIL_HOURLY_LIMIT (%d) 必须大于 0", cfg.MailHourlyLimit)
	}
	if cfg.MailContact != "" {
		if addr, err := mail.ParseAddress(cfg.MailContact); err != nil || addr.Address != cfg.MailContact {
			return cfg, errors.New("GEASS_USER_MAIL_CONTACT 必须是一个邮箱地址 (不带名字)")
		}
	}
	if cfg.MailHeaderImage != "" {
		if u, err := url.Parse(cfg.MailHeaderImage); err != nil || u.Scheme != "https" || u.Host == "" {
			return cfg, errors.New("GEASS_USER_MAIL_HEADER_IMAGE 必须是完整的 https 地址")
		}
	}
	if err := cfg.validateSocialLogin(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// minRootSecretBytes 根密钥的最短长度: 派生出的密钥至少与 HMAC-SHA256 的输出等长才不被它削弱。
const minRootSecretBytes = 32

// SocialLoginConfigured 配没配第三方登录: 看 Google 客户端。LoadConfig 返回之后, 配了就是五项齐全的。
func (c Config) SocialLoginConfigured() bool { return c.GoogleClientID != "" }

// validateSocialLogin 第三方登录的配置: 不能只配一半, 给了的不能写错。⛔ 报错里不带值 (有密钥)。
func (c Config) validateSocialLogin() error {
	if c.GoogleClientID != "" || c.GoogleClientSecret != "" {
		var missing []string
		for _, item := range []struct{ name, value string }{
			{"GEASS_USER_PUBLIC_URL", c.PublicURL},
			{"GEASS_USER_FRONTEND_BASE_URL", c.FrontendBaseURL},
			{"GEASS_USER_GOOGLE_CLIENT_ID", c.GoogleClientID},
			{"GEASS_USER_GOOGLE_CLIENT_SECRET", c.GoogleClientSecret},
			{"GEASS_USER_AUTH_ROOT_SECRET", c.AuthRootSecret},
		} {
			if item.value == "" {
				missing = append(missing, item.name)
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("第三方登录只配了一半, 还缺: %s", strings.Join(missing, ", "))
		}
	}
	for name, value := range map[string]string{"GEASS_USER_PUBLIC_URL": c.PublicURL, "GEASS_USER_FRONTEND_BASE_URL": c.FrontendBaseURL} {
		if value == "" {
			continue
		}
		if err := federation.CheckOrigin(value); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if n := len(c.AuthRootSecret); n > 0 && n < minRootSecretBytes {
		return fmt.Errorf("GEASS_USER_AUTH_ROOT_SECRET 只有 %d 字节, 至少要 %d 字节", n, minRootSecretBytes)
	}
	return nil
}
