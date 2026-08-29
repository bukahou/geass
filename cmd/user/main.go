// Command user 启动 user 服务进程。
//
// 比其他服务多 2 个步骤:
//
//	3.1 按 env 选 verification.Store 实现 (memory / redis / redis-sentinel)
//	3.2 按 env 选 mailer.Mailer 实现 (noop / smtp)
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/bukahou/geass-v3/internal/user"
	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/config"
	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/service"
	"github.com/bukahou/geass-v3/internal/user/verification"
	"github.com/bukahou/geass-v3/pkg/gormdb"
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
	verifStore, err := buildVerificationStore(cfg)
	if err != nil {
		slog.Error("初始化 verification.Store 失败", "err", err)
		os.Exit(1)
	}

	// ---- mailer.Mailer 选实现 (按 env) ----
	mailerSvc, err := buildMailer(cfg)
	if err != nil {
		slog.Error("初始化 mailer 失败", "err", err)
		os.Exit(1)
	}

	// ---- 业务装配 ----
	mux := http.NewServeMux()
	user.Register(mux, user.Deps{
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
	})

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
