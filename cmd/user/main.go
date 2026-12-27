// Command user 启动 user 服务进程。
//
// 比其他服务多的: 按 env 选发信 (noop / smtp) 与泄露口令检查, 接吊销纪元的 Redis, 关停时等在途的信发完。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user"
	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/config"
	"github.com/bukahou/geass/internal/user/identitykernel"
	"github.com/bukahou/geass/internal/user/mailer"
	"github.com/bukahou/geass/internal/user/retention"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/gormdb"
	otelx "github.com/bukahou/geass/pkg/otel"
	"github.com/bukahou/geass/pkg/redistarget"
	"github.com/bukahou/geass/pkg/revocationstore"
	"github.com/bukahou/geass/pkg/server"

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

	// ---- 发信选实现 (按 env) ----
	messageSender, err := buildMailer(cfg)
	if err != nil {
		slog.Error("初始化 mailer 失败", "err", err)
		return 1
	}

	// ---- 准入策略 (谁能建号) ----
	admission, err := identitykernel.ParseAdmission(cfg.RegisterAdmission)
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
	// Redis 可选: 没配不启用; 配了连不上照常启动、用到时再连; 配置写错拒绝启动 (见 pkg/revocationstore)。
	// ⚠️ 与 gateway 必须选到同一个 Redis 与同一个 key 前缀 (GEASS_REVOCATION_KEY_PREFIX 两侧共用)。
	backgroundCtx, stopBackground := context.WithCancel(context.Background())
	defer stopBackground()
	epochs, err := revocationstore.OpenOptional(backgroundCtx, redistarget.Target{
		Kind: cfg.RevocationStore, URL: cfg.RedisURL,
		MasterName: cfg.RedisMasterName, SentinelAddrs: cfg.RedisSentinelAddrs, DB: cfg.RedisDB,
	}, cfg.RevocationKeyPrefix)
	if err != nil {
		slog.Error("装配吊销纪元失败", "store", cfg.RevocationStore, "err", err)
		return 1
	}
	slog.Info("吊销纪元已装配", "store", cfg.RevocationStore, "enabled", epochs != nil, "prefix", cfg.RevocationKeyPrefix)
	// 安全开关取了较弱的一边时说清代价 (部署有意如此时也照常启动)
	if epochs == nil {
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

	background, err := user.Register(backgroundCtx, mux, user.Deps{
		DB:              gormDB,
		AuthClient:      authClient,
		Messages:        messageSender,
		MailContact:     cfg.MailContact,
		MailHeaderImage: cfg.MailHeaderImage,
		MailHourlyLimit: cfg.MailHourlyLimit,
		// 验证码的 HMAC 密钥 (凭证)
		VerificationPepper: []byte(cfg.VerificationPepper),
		AccessTokenTTL:     time.Duration(cfg.AccessTokenTTLSeconds) * time.Second,
		RefreshTokenTTL:    time.Duration(cfg.RefreshTokenTTLSeconds) * time.Second,
		RefreshReuseGrace:  cfg.RefreshReuseGrace,
		Admission:          admission,
		BreachChecker:      breachChecker,
		Epochs:             epochs,
		PermCache:          permCache,
		LoginsKeptFor:      cfg.RetentionLogins,
		SocialLogin:        socialLoginConfig(cfg, admission),
		FrontendBaseURL:    cfg.FrontendBaseURL,
		AuthRootSecret:     cfg.AuthRootSecret,
	})
	if err != nil {
		slog.Error("业务装配失败", "err", err)
		return 1
	}
	background.Start(backgroundCtx)

	// ---- 定期清理 (失效会话 / 登录历史, 与换内核之前留下的登录失败计数、验证码) ----
	sweeper, err := retention.NewSweeper(cfg.RetentionInterval, user.RetentionJobs(gormDB, user.RetentionKeep{
		Failures: cfg.RetentionFailures, Verifications: cfg.RetentionVerifications,
		Sessions: cfg.RetentionSessions, Logins: cfg.RetentionLogins, Mail: cfg.RetentionMail,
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
		"sessions", cfg.RetentionSessions.String(), "logins", cfg.RetentionLogins.String(), "mail", cfg.RetentionMail.String())

	// ---- 启动 + 优雅关停 ----
	stopping := noteStopSignal()
	runErr := server.Run(
		context.Background(),
		server.Config{Addr: cfg.GRPCPort},
		mux,
		server.WithKind(server.Kind(cfg.ServerKind)),
	)
	// 已经不接请求了 (不管是不是正常停下的): 等在途的信发完, 不等就丢了
	drainCtx, cancelDrain := context.WithTimeout(context.Background(), drainBudget(stopping()))
	defer cancelDrain()
	background.Drain(drainCtx)
	if runErr != nil {
		slog.Error("服务运行失败", "err", runErr)
		return 1
	}
	return 0
}

const (
	// maxDrain 关停时最多等在途的信多久
	maxDrain = 20 * time.Second
	// afterSignal 从收到停止信号起, 到开始刷出日志与追踪为止一共能用多久。
	//
	// Pod 的宽限是 30 秒, 里面先有 5 秒的 preStop, 收到信号之后只剩 25 秒; 停止接请求最多 10 秒 (pkg/server 的
	// ShutdownTimeout), 再给 OTel 刷缓冲区留 4 秒。⛔ 不能不看已经过了多久就固定等 20 秒: 停得慢时会超过宽限, 被强制结束。
	afterSignal = 21 * time.Second
)

// drainBudget 现在还能等多久; since 是收到停止信号之后过了多久。
func drainBudget(since time.Duration) time.Duration {
	return max(0, min(maxDrain, afterSignal-since))
}

// noteStopSignal 记下停止信号是什么时候来的; 返回的函数给出那之后过了多久 (没来过是 0)。
// 停止本身仍由 pkg/server 处理, 这里只是另听一份。
func noteStopSignal() (since func() time.Duration) {
	var at atomic.Pointer[time.Time]
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-signals
		now := time.Now()
		at.Store(&now)
	}()
	return func() time.Duration {
		if t := at.Load(); t != nil {
			return time.Since(*t)
		}
		return 0
	}
}

// socialLoginConfig 第三方登录的配置; 没配 Google 客户端时是 nil (配了一半在 LoadConfig 就拒绝启动)。
func socialLoginConfig(cfg config.Config, admission identitykernel.Admission) *identitykernel.SocialConfig {
	if !cfg.SocialLoginConfigured() {
		slog.Info("第三方登录没有装配: 没配 Google 客户端 (GEASS_USER_GOOGLE_CLIENT_ID / GEASS_USER_GOOGLE_CLIENT_SECRET), 登录入口按暂时不可用处理")
		return nil
	}
	return &identitykernel.SocialConfig{
		PublicURL: cfg.PublicURL, FrontendBaseURL: cfg.FrontendBaseURL, RootSecret: cfg.AuthRootSecret,
		Upstream: identitykernel.GoogleUpstream(cfg.GoogleClientID, cfg.GoogleClientSecret), Admission: admission,
	}
}

// buildMailer 按 env 选发信的实现。
func buildMailer(cfg config.Config) (localaccount.MessageSender, error) {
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
		return mailer.NewNoopMailer(), nil
	default:
		return nil, fmtError("不支持的 mailer: " + cfg.Mailer)
	}
}

func fmtError(msg string) error {
	return &configError{msg: msg}
}

type configError struct{ msg string }

func (e *configError) Error() string { return e.msg }

// buildBreachChecker 按配置选实现。
//
// ⚠️ 返回 nil 是合法的 (不检查, 启动日志写明); ⛔ 但那与"构造失败"是两回事: 前者是选择, 后者是错误。
func buildBreachChecker(cfg config.Config) (localaccount.BreachChecker, error) {
	switch cfg.BreachChecker {
	case "", "noop":
		return nil, nil
	case "pwned":
		return localaccount.NewPwnedBreachChecker(), nil
	case "local":
		if cfg.BreachDataPath == "" {
			return nil, fmt.Errorf("BreachChecker=local 但没配 GEASS_USER_BREACH_DATA_PATH")
		}
		return localaccount.NewLocalBreachList(cfg.BreachDataPath)
	default:
		return nil, fmt.Errorf("不支持的 BreachChecker: %s", cfg.BreachChecker)
	}
}
