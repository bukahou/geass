// Package config 是 user 服务的运行时配置加载。
//
// 配置项多于其他服务, 因为含:
//   - DB / 端口 (基础)
//   - AuthGRPCURL (调 auth.Sign)
//   - Mailer + SMTP* + FrontendURL (邮件发送)
//   - Token TTL (access / refresh)
package config

import (
	"fmt"
	"time"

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
	// AccessTokenTTL: 短 token, 默认 1h
	// RefreshTokenTTL: 长 token, 默认 30d (2592000s)
	AccessTokenTTLSeconds  int64 `env:"GEASS_USER_ACCESS_TTL"  envDefault:"3600"`
	RefreshTokenTTLSeconds int64 `env:"GEASS_USER_REFRESH_TTL" envDefault:"2592000"`

	// ========== 验证码 (批次四: 存 verification_tokens 表, 不再用 Redis) ==========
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
	// ⚠️ 默认 "noop" —— 模块层面不该假设消费者愿意出网。
	// ⭐ 但 geass 生产【开在线实现】(用户裁决 2026-09-05: 检测 + 警告放行),
	// 由集群 ConfigMap 覆盖成 "pwned"。
	//
	// ⛔ 谁把生产改回 noop, 症状是"永远不再有泄露警告"——
	// 与"所有人的口令都很好"完全无法区分。所以启动日志会打出
	// 当前实现名(见 register.go 的 "口令策略已装配"), 那是唯一的可见性。
	//
	//	"noop"   不检查 (默认)
	//	"pwned"  在线 HIBP Range API (k-anonymity, 只发 SHA-1 前 5 位)
	//	"local"  离线数据集, 需同时配 BreachDataPath
	BreachChecker string `env:"GEASS_USER_BREACH_CHECKER" envDefault:"noop"`

	// BreachDataPath 离线数据集路径 (仅 BreachChecker=local 时用)。
	BreachDataPath string `env:"GEASS_USER_BREACH_DATA_PATH"`

	// ========== 吊销纪元 (批次三 D1) ==========
	//
	// ⚠️ user 侧【写】纪元(改密/封禁/全部登出), gateway 侧【读】。
	// ⛔ 两侧的 Redis 与 key 前缀必须完全一致 —— 一边写一边读不到,
	// 症状是"吊销永远不生效", 而两边各自看都健康。
	//
	//	"none" / "redis" / "redis-sentinel"
	RevocationStore string `env:"GEASS_USER_REVOCATION_STORE" envDefault:"none"`

	// ⚠️ 这两个与 gateway 的同名变量【共用一个环境变量名】(无服务前缀),
	// 就是为了让"两侧必须一致"这件事在配置层面【难以写错】。
	RevocationKeyPrefix string        `env:"GEASS_REVOCATION_KEY_PREFIX" envDefault:"geass:revoke:"`
	RevocationTTL       time.Duration `env:"GEASS_REVOCATION_TTL"        envDefault:"1h"`

	// PermCache 权限缓存开关。
	//
	// ⚠️ 该缓存的代码与设计论证(见 service/permission_cache.go)一直都在,
	// 但 cmd/user/main.go 从未给 Deps.PermCache 赋值 → 恒为 nil →
	// ⛔ 整段设计【适用于零行代码】, 一直走的是"每次查库"。
	// 批次三接 Redis 时一并接上。
	//
	//	"none" (默认, 每次查库) / "redis" / "redis-sentinel"
	PermCache string `env:"GEASS_USER_PERM_CACHE" envDefault:"none"`

	// ========== 邮件 ==========
	// Mailer: "noop" (默认, console 输出) / "smtp" (真发邮件)
	Mailer string `env:"GEASS_USER_MAILER" envDefault:"smtp"`

	// SMTP* 仅 Mailer=smtp 时必填
	SMTPHost     string `env:"GEASS_SMTP_HOST"     envDefault:"smtp.gmail.com"`
	SMTPPort     int    `env:"GEASS_SMTP_PORT"     envDefault:"587"`
	SMTPUsername string `env:"GEASS_SMTP_USERNAME"`
	SMTPPassword string `env:"GEASS_SMTP_PASSWORD"`
	SMTPFrom     string `env:"GEASS_SMTP_FROM"     envDefault:"Geass <noreply@bukahou.com>"`

	// FrontendURL: 邮件中链接的 base URL, e.g. "https://geass.bukahou.com"
	FrontendURL string `env:"GEASS_FRONTEND_URL" envDefault:"http://localhost:3000"`

	// ========== 邮件 Token TTL ==========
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

	VerifyEmailTTLSeconds   int64 `env:"GEASS_USER_VERIFY_EMAIL_TTL"   envDefault:"86400"` // 24h
	ResetPasswordTTLSeconds int64 `env:"GEASS_USER_RESET_PASSWORD_TTL" envDefault:"3600"`  // 1h
}

func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 user 配置失败: %w", err)
	}
	// 吊销纪元的 TTL 必须覆盖 access token 的寿命: 纪元先过期的话, 被吊销的 token 在剩余寿命里会复活
	if access := time.Duration(cfg.AccessTokenTTLSeconds) * time.Second; cfg.RevocationStore != "none" && cfg.RevocationTTL < access {
		return cfg, fmt.Errorf("GEASS_REVOCATION_TTL (%s) 短于 access token TTL (%s): 纪元先过期, 被吊销的 token 会复活",
			cfg.RevocationTTL, access)
	}
	return cfg, nil
}
