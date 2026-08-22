// Command auth 启动 auth 服务进程。
//
// 跟 cmd/media / cmd/history / cmd/favorite 的核心差异:
//   - 无 DB (auth 是无状态 Token Factory)
//   - 无 mediaClient (auth 不调任何下游)
//   - 多一个 JWT codec 初始化步骤
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/bukahou/geass-v3/internal/auth"
	"github.com/bukahou/geass-v3/internal/auth/config"
	"github.com/bukahou/geass-v3/internal/auth/jwt"
	otelx "github.com/bukahou/geass-v3/pkg/otel"
	"github.com/bukahou/geass-v3/pkg/server"

	_ "github.com/bukahou/geass-v3/pkg/server/nethttp"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// OTel 分布式追踪: 必须在业务启动前初始化, 且 shutdown 必须 defer ——
	// 不 flush 的话, BatchSpanProcessor 缓冲区里的 span 会随进程退出丢失。
	// 未配置 OTEL_EXPORTER_OTLP_ENDPOINT 时 Init 返回 no-op, 不影响本地运行。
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
	slog.Info("auth 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"issuer", cfg.Issuer,
		"default_ttl_seconds", cfg.DefaultTTLSeconds,
		"server_kind", cfg.ServerKind,
	)

	// ---- JWT Codec 初始化 ----
	codec, err := jwt.NewCodec(
		cfg.JWTSecret,
		cfg.Issuer,
		time.Duration(cfg.DefaultTTLSeconds)*time.Second,
	)
	if err != nil {
		slog.Error("初始化 JWT codec 失败", "err", err)
		os.Exit(1)
	}

	// ---- 业务装配 ----
	mux := http.NewServeMux()
	auth.Register(mux, codec)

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
