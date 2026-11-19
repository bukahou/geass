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

	"github.com/bukahou/geass/internal/auth"
	"github.com/bukahou/geass/internal/auth/config"
	"github.com/bukahou/geass/internal/auth/jwt"
	otelx "github.com/bukahou/geass/pkg/otel"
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
		return 1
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
		return 1
	}
	return 0
}
