// Command user 启动 user 服务进程。
//
// 比其他服务多 2 个步骤:
//
//	3.1 按 env 选 verification.Store 实现 (memory / redis / redis-sentinel)
//	3.2 按 env 选 mailer.Mailer 实现 (noop / smtp)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/bukahou/geass-v3/internal/user"
	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/config"
	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/service"
	"github.com/bukahou/geass-v3/internal/user/verification"
	"github.com/bukahou/geass-v3/pkg/cache"
	"github.com/bukahou/geass-v3/pkg/gormdb"
	"github.com/bukahou/geass-v3/pkg/localauth"
	otelx "github.com/bukahou/geass-v3/pkg/otel"
	"github.com/bukahou/geass-v3/pkg/server"

	_ "github.com/bukahou/geass-v3/pkg/server/nethttp"
)

func main() {
	// OTel 追踪 + 日志: 必须在任何业务代码之前初始化 ——
	// 它同时负责设置 slog 默认 logger (stdout JSON + OTLP fan-out),
	// 所以在它返回之前打的日志会走 slog 内置的 text handler, 格式不一致。
	//
	// shutdown 必须 defer: 不 flush 的话, 两个 BatchProcessor 缓冲区里的
	// span 与日志会随进程退出丢失 —— 而退出前最后几条往往正是错误现场。
	// 未配置 OTEL_EXPORTER_OTLP_ENDPOINT 时 Init 走 no-op (仅 stdout), 不影响本地运行。
	otelShutdown, err := otelx.Init(context.Background())
	if err != nil {
		slog.Error("OTel 初始化失败", "err", err)
		os.Exit(1)
	}
	defer func() {
		if err := otelShutdown(context.Background()); err != nil {
			slog.Warn("OTel 关停异常", "err", err)
		}
	}()

	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Error("加载配置失败", "err", err)
		os.Exit(1)
	}
	slog.Info("user 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"auth_grpc_url", cfg.AuthGRPCURL,
		"verification_store", cfg.VerificationStore,
		"mailer", cfg.Mailer,
		"server_kind", cfg.ServerKind,
	)

	// ---- 基础设施 ----
	gormDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		os.Exit(1)
	}

	authClient := client.NewAuthClient(cfg.AuthGRPCURL)

	// ---- verification.Store 选实现 (按 env) ----
	// 验证码存储的两类失败要分开处置 (详见 verification.ErrUnavailable 的说明):
	// 连不上 Redis → 降级为内存实现继续启动, 保住登录等不碰它的功能;
	// 配置写错   → 立刻炸, 那不会自愈。
	verifStore, err := buildVerificationStore(cfg)
	if errors.Is(err, verification.ErrUnavailable) {
		slog.Error("Redis 连接失败, 验证码存储【降级为进程内存】—— 登录/会话/profile 不受影响, "+
			"但注册与忘记密码在多副本下会随机失败(码存 Pod A, 验码可能落到 Pod B)。"+
			"⚠️ 降级【不会自动恢复】: Redis 回来后需重启本服务才会重新使用 Redis",
			"store", cfg.VerificationStore, "err", err)
		verifStore = verification.NewMemoryStore()
	} else if err != nil {
		slog.Error("验证码存储【配置错误】, 拒绝启动 (这不会自愈, 需修配置)",
			"store", cfg.VerificationStore, "err", err)
		os.Exit(1)
	}

	// ---- mailer.Mailer 选实现 (按 env) ----
	mailerSvc, err := buildMailer(cfg)
	if err != nil {
		slog.Error("初始化 mailer 失败", "err", err)
		os.Exit(1)
	}

	// ---- 准入策略 (谁能建号) ----
	admission, err := buildAdmission(cfg.RegisterAdmission)
	if err != nil {
		slog.Error("解析注册准入策略失败", "err", err, "value", cfg.RegisterAdmission)
		os.Exit(1)
	}
	slog.Info("注册准入策略已装配", "policy", cfg.RegisterAdmission)

	// ---- 业务装配 ----
	mux := http.NewServeMux()
	// ---- 泄露口令检查 (§14) ----
	//
	// ⚠️ 构造失败【直接退出】而不是降级成 noop:
	// 配了 local 却装不上数据集, 那是部署错误。
	// ⛔ 静默变成"不检查"的话, 没有任何人会发现 —— 它与
	// "所有人的口令都很好"完全无法区分。
	breachChecker, err := buildBreachChecker(cfg)
	if err != nil {
		slog.Error("装配泄露口令检查失败", "kind", cfg.BreachChecker, "err", err)
		os.Exit(1)
	}

	// ---- 吊销纪元 (批次三 D1) ----
	revocationStore, err := buildUserRevocationStore(cfg)
	if err != nil {
		slog.Error("装配吊销纪元失败", "store", cfg.RevocationStore, "err", err)
		os.Exit(1)
	}
	revocation := localauth.NewRevocationChecker(revocationStore,
		localauth.WithRevocationAudit(func(ctx context.Context, e localauth.AuditEvent) {
			slog.WarnContext(ctx, "吊销纪元查询不可用",
				"event", string(e.Kind), "user_id", e.UserID, "detail", e.Detail)
		}))
	slog.Info("吊销纪元已装配", "store", cfg.RevocationStore,
		"enabled", revocation.Enabled(), "prefix", cfg.RevocationKeyPrefix)

	// ---- 权限缓存 ----
	//
	// ⚠️ 这一段此前【从来没有存在过】—— Deps.PermCache 恒为 nil,
	// 于是 permission_cache.go 那一大段设计论证适用于零行代码。
	permCache, err := buildPermCache(cfg)
	if err != nil {
		slog.Error("装配权限缓存失败", "cache", cfg.PermCache, "err", err)
		os.Exit(1)
	}
	slog.Info("权限缓存已装配", "cache", cfg.PermCache)

	if err := user.Register(mux, user.Deps{
		DB:         gormDB,
		AuthClient: authClient,
		VerifStore: verifStore,
		Mailer:     mailerSvc,
		AuthSvcCfg: service.AuthServiceConfig{
			AccessTokenTTL:  time.Duration(cfg.AccessTokenTTLSeconds) * time.Second,
			RefreshTokenTTL: time.Duration(cfg.RefreshTokenTTLSeconds) * time.Second,
		},
		UserSvcCfg: service.UserServiceConfig{
			FrontendURL:      cfg.FrontendURL,
			VerifyEmailTTL:   time.Duration(cfg.VerifyEmailTTLSeconds) * time.Second,
			ResetPasswordTTL: time.Duration(cfg.ResetPasswordTTLSeconds) * time.Second,
		},
		Admission:     admission,
		BreachChecker: breachChecker,
		Revocation:    revocation,
		PermCache:     permCache,
	}); err != nil {
		slog.Error("业务装配失败", "err", err)
		os.Exit(1)
	}

	// ---- 启动 + 优雅关停 ----
	if err := server.Run(
		context.Background(),
		server.Config{Addr: cfg.GRPCPort},
		mux,
		server.WithKind(server.Kind(cfg.ServerKind)),
	); err != nil {
		slog.Error("服务运行失败", "err", err)
		os.Exit(1)
	}
}

// buildVerificationStore 按 env 选 store 实现 (Registry 风格)。
func buildVerificationStore(cfg config.Config) (verification.Store, error) {
	switch cfg.VerificationStore {
	case "redis-sentinel":
		return verification.NewRedisSentinelStore(
			cfg.RedisMasterName, cfg.RedisSentinelAddrs, cfg.RedisDB, cfg.RedisKeyPrefix)
	case "redis":
		return verification.NewRedisStore(cfg.RedisURL, cfg.RedisKeyPrefix)
	case "memory", "":
		// ⚠️ 进程内存: 仅本地开发。多副本部署下发码与验码可能落在不同 Pod, 注册会随机失败。
		return verification.NewMemoryStore(), nil
	default:
		return nil, fmtError("不支持的 verification store: " + cfg.VerificationStore)
	}
}

// buildMailer 按 env 选 mailer 实现。
func buildMailer(cfg config.Config) (mailer.Mailer, error) {
	switch cfg.Mailer {
	case "smtp":
		if cfg.SMTPUsername == "" || cfg.SMTPPassword == "" {
			return nil, fmtError("Mailer=smtp 需要配 GEASS_SMTP_USERNAME + GEASS_SMTP_PASSWORD")
		}
		return mailer.NewSMTPMailer(mailer.SMTPConfig{
			Host:     cfg.SMTPHost,
			Port:     cfg.SMTPPort,
			Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword,
			From:     cfg.SMTPFrom,
		}), nil
	case "noop", "":
		return mailer.NewNoopMailer(slog.Default()), nil
	default:
		return nil, fmtError("不支持的 mailer: " + cfg.Mailer)
	}
}

func fmtError(msg string) error {
	return &configError{msg: msg}
}

type configError struct{ msg string }

func (e *configError) Error() string { return e.msg }

// buildAdmission 把配置串解析成准入策略。
//
// 取值: "all" / "none" / "domains:a.com,b.com"
//
// ⛔ 无法识别的取值【报错而不是回退到某个默认】。
// 回退是这类开关最典型的失效方式: 一个拼错的策略名会静默变成"谁都能注册",
// 而配置文件里明明白白写着一条看起来很严的规则 —— 没有任何症状提示它没生效。
// 报错则让拼错在启动时立刻可见。
func buildAdmission(spec string) (localauth.Admission, error) {
	switch {
	case spec == "all":
		return localauth.AdmitAll(), nil
	case spec == "none":
		return localauth.AdmitNone(), nil
	case strings.HasPrefix(spec, "domains:"):
		list := strings.Split(strings.TrimPrefix(spec, "domains:"), ",")
		// ⚠️ 空列表 = 拒绝所有 (见 AdmitEmailDomains)。这里提前拦一道并说清楚,
		// 否则 "domains:" 这个明显是写漏了的配置会安静地把注册全关掉。
		var n int
		for _, d := range list {
			if strings.TrimSpace(d) != "" {
				n++
			}
		}
		if n == 0 {
			return nil, errors.New(`"domains:" 后面没有任何域名 —— 想关闭注册请显式写 "none"`)
		}
		return localauth.AdmitEmailDomains(list...), nil
	default:
		return nil, fmt.Errorf("无法识别的准入策略 %q (可选: all / none / domains:a.com,b.com)", spec)
	}
}

// buildBreachChecker 按配置选实现 (Registry 风格, 与 media 的 buildCache 同构)。
//
// ⚠️ 返回 nil 是合法的 —— Deps.BreachChecker 为 nil 时模块内部
// 换成 no-op。⛔ 但那与"构造失败"是两回事: 前者是选择, 后者是错误。
func buildBreachChecker(cfg config.Config) (localauth.BreachChecker, error) {
	switch cfg.BreachChecker {
	case "", "noop":
		return nil, nil // 模块内部换 no-op
	case "pwned":
		return localauth.NewPwnedRangeChecker(), nil
	case "local":
		if cfg.BreachDataPath == "" {
			return nil, fmt.Errorf("BreachChecker=local 但没配 GEASS_USER_BREACH_DATA_PATH")
		}
		return localauth.NewLocalBreachChecker(cfg.BreachDataPath)
	default:
		return nil, fmt.Errorf("不支持的 BreachChecker: %s", cfg.BreachChecker)
	}
}

// buildUserRevocationStore 与 gateway 的 buildRevocationStore 同构。
//
// ⚠️ 两处必须选到【同一个 Redis 与同一个 key 前缀】——
// 前缀共用一个无服务前缀的环境变量(GEASS_REVOCATION_KEY_PREFIX)正是为此。
func buildUserRevocationStore(cfg config.Config) (localauth.RevocationStore, error) {
	switch cfg.RevocationStore {
	case "", "none":
		return nil, nil
	case "redis":
		return localauth.NewRedisRevocationStore(
			cfg.RedisURL, cfg.RevocationKeyPrefix, cfg.RevocationTTL)
	case "redis-sentinel":
		return localauth.NewRedisSentinelRevocationStore(
			cfg.RedisMasterName, cfg.RedisSentinelAddrs, cfg.RedisDB,
			cfg.RevocationKeyPrefix, cfg.RevocationTTL)
	default:
		return nil, fmt.Errorf("不支持的 RevocationStore: %s", cfg.RevocationStore)
	}
}

// buildPermCache 权限缓存。
//
// ⚠️ 返回 nil 是合法的 —— userService 对 nil 的处置是"每次查库",
// 那正是本特性接上之前一直在跑的路径。
func buildPermCache(cfg config.Config) (cache.Cache, error) {
	switch cfg.PermCache {
	case "", "none":
		return nil, nil
	case "redis":
		return cache.NewRedisCache(cfg.RedisURL)
	case "redis-sentinel":
		return cache.NewRedisSentinelCache(cfg.RedisMasterName, cfg.RedisSentinelAddrs, cfg.RedisDB)
	default:
		return nil, fmt.Errorf("不支持的 PermCache: %s", cfg.PermCache)
	}
}
