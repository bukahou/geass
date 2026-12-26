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

	"github.com/bukahou/geass/internal/user"
	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/config"
	"github.com/bukahou/geass/internal/user/mailer"
	"github.com/bukahou/geass/internal/user/retention"
	"github.com/bukahou/geass/internal/user/service"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/gormdb"
	otelx "github.com/bukahou/geass/pkg/otel"
	"github.com/bukahou/geass/pkg/redistarget"
	"github.com/bukahou/geass/pkg/revocationstore"
	"github.com/bukahou/geass/pkg/server"
	"github.com/bukahou/gokit/localauth"

	_ "github.com/bukahou/geass/pkg/server/nethttp"
)

func main() { os.Exit(run()) }

// run 装配并运行服务, 返回进程退出码。
// ⚠️ 失败时 return 而不是 os.Exit: os.Exit 不执行 defer, OTel 缓冲区里最后的 span 与日志 (往往正是错误现场) 会丢。
func run() int {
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
		return 1
	}
	defer func() {
		if err := otelShutdown(context.Background()); err != nil {
			slog.Warn("OTel 关停异常", "err", err)
		}
	}()

	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Error("加载配置失败", "err", err)
		return 1
	}
	slog.Info("user 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"auth_grpc_url", cfg.AuthGRPCURL,
		"mailer", cfg.Mailer,
		"server_kind", cfg.ServerKind,
	)

	// ---- 基础设施 ----
	gormDB, closeDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		return 1
	}
	defer closeDB()

	authClient := client.NewAuthClient(cfg.AuthGRPCURL)

	// ---- mailer.Mailer 选实现 (按 env) ----
	mailerSvc, err := buildMailer(cfg)
	if err != nil {
		slog.Error("初始化 mailer 失败", "err", err)
		return 1
	}

	// ---- 准入策略 (谁能建号) ----
	admission, err := buildAdmission(cfg.RegisterAdmission)
	if err != nil {
		slog.Error("解析注册准入策略失败", "err", err, "value", cfg.RegisterAdmission)
		return 1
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
		return 1
	}

	// ---- 吊销纪元 (批次三 D1) ----
	// Redis 可选: 没配不启用; 配了连不上带后台重连继续; 配置写错拒绝启动 (见 pkg/revocationstore)。
	// ⚠️ 与 gateway 必须选到同一个 Redis 与同一个 key 前缀 (GEASS_REVOCATION_KEY_PREFIX 两侧共用)。
	backgroundCtx, stopBackground := context.WithCancel(context.Background())
	defer stopBackground()
	revocationStore, err := revocationstore.OpenOptional(backgroundCtx, redistarget.Target{
		Kind: cfg.RevocationStore, URL: cfg.RedisURL,
		MasterName: cfg.RedisMasterName, SentinelAddrs: cfg.RedisSentinelAddrs, DB: cfg.RedisDB,
	}, cfg.RevocationKeyPrefix, cfg.RevocationTTL)
	if err != nil {
		slog.Error("装配吊销纪元失败", "store", cfg.RevocationStore, "err", err)
		return 1
	}
	revocation := localauth.NewRevocationChecker(revocationStore,
		localauth.WithRevocationAudit(func(ctx context.Context, e localauth.AuditEvent) {
			slog.WarnContext(ctx, "吊销纪元查询不可用",
				"event", string(e.Kind), "user_id", e.UserID, "detail", e.Detail)
		}))
	slog.Info("吊销纪元已装配", "store", cfg.RevocationStore,
		"enabled", revocation.Enabled(), "prefix", cfg.RevocationKeyPrefix)
	// 安全开关取了较弱的一边时说清代价 (部署有意如此时也照常启动)
	if !revocation.Enabled() {
		slog.Warn("吊销纪元未启用: 改密、封禁、登出对已签发的 access token 要等它过期才生效",
			"access_ttl_s", cfg.AccessTokenTTLSeconds)
	}
	if breachChecker == nil {
		slog.Warn("泄露口令检查未启用: 设密码时不比对已泄露口令库", "breach_checker", cfg.BreachChecker)
	}

	// ---- 权限缓存 ----
	//
	// ⚠️ 这一段此前【从来没有存在过】—— Deps.PermCache 恒为 nil,
	// 于是 permission_cache.go 那一大段设计论证适用于零行代码。
	// Redis 可选: 没配时每次查库; 配了连不上带重连继续 (连上前按未命中查库); 配置写错拒绝启动。
	permCache, permCacheEnabled, err := cache.OpenOptional(redistarget.Target{
		Kind: cfg.PermCache, URL: cfg.RedisURL,
		MasterName: cfg.RedisMasterName, SentinelAddrs: cfg.RedisSentinelAddrs, DB: cfg.RedisDB,
	}, "user 权限缓存")
	if err != nil {
		slog.Error("权限缓存配置错误, 拒绝启动", "cache", cfg.PermCache, "err", err)
		return 1
	}
	if !permCacheEnabled {
		permCache = nil // userService 对 nil 的处置是每次查库, 失效也不必发
	}
	slog.Info("权限缓存已装配", "cache", cfg.PermCache, "enabled", permCacheEnabled)

	if err := user.Register(mux, user.Deps{
		DB:         gormDB,
		AuthClient: authClient,
		// ⭐ 批次四: 验证码 pepper (凭证, 来自 K8s Secret / 本地 env)
		VerificationPepper: []byte(cfg.VerificationPepper),
		Mailer:             mailerSvc,
		AuthSvcCfg: service.AuthServiceConfig{
			AccessTokenTTL: time.Duration(cfg.AccessTokenTTLSeconds) * time.Second,
		},
		RefreshTokenTTL:   time.Duration(cfg.RefreshTokenTTLSeconds) * time.Second,
		RefreshReuseGrace: cfg.RefreshReuseGrace,
		Admission:         admission,
		BreachChecker:     breachChecker,
		Revocation:        revocation,
		PermCache:         permCache,
		LoginsKeptFor:     cfg.RetentionLogins,
	}); err != nil {
		slog.Error("业务装配失败", "err", err)
		return 1
	}

	// ---- 定期清理 (登录失败计数 / 验证码 / 失效会话 / 登录历史) ----
	sweeper, err := retention.NewSweeper(cfg.RetentionInterval, user.RetentionJobs(gormDB, user.RetentionKeep{
		Failures: cfg.RetentionFailures, Verifications: cfg.RetentionVerifications,
		Sessions: cfg.RetentionSessions, Logins: cfg.RetentionLogins,
	})...)
	if err != nil {
		slog.Error("装配定期清理失败", "err", err)
		return 1
	}
	sweeperCtx, stopSweeper := context.WithCancel(context.Background())
	defer stopSweeper()
	go sweeper.Run(sweeperCtx)
	slog.Info("定期清理已装配", "interval", cfg.RetentionInterval.String(),
		"failures", cfg.RetentionFailures.String(), "verifications", cfg.RetentionVerifications.String(),
		"sessions", cfg.RetentionSessions.String(), "logins", cfg.RetentionLogins.String())

	// ---- 启动 + 优雅关停 ----
	if err := server.Run(
		context.Background(),
		server.Config{Addr: cfg.GRPCPort},
		mux,
		server.WithKind(server.Kind(cfg.ServerKind)),
	); err != nil {
		slog.Error("服务运行失败", "err", err)
		return 1
	}
	return 0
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
