// Command history 启动 history 服务进程。
//
// 跟 cmd/media 的差异:
//   - 多一个跨服务依赖: media client (调 media 服务 enrich)
//   - 端口不同: 9003 (media 是 9002)
//   - 配置项不同 (无 CDNBaseURL, 多 MediaGRPCURL)
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/bukahou/geass-v3/internal/history"
	"github.com/bukahou/geass-v3/internal/history/client"
	"github.com/bukahou/geass-v3/internal/history/config"
	"github.com/bukahou/geass-v3/pkg/gormdb"
	otelx "github.com/bukahou/geass-v3/pkg/otel"
	"github.com/bukahou/geass-v3/pkg/server"

	// _ import 触发 nethttp 实现注册到 Registry。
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
	slog.Info("history 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"media_grpc_url", cfg.MediaGRPCURL,
		"server_kind", cfg.ServerKind,
	)

	// ---- 基础设施 ----
	gormDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		os.Exit(1)
	}

	// 跨服务 client (调 media 4 个 subservice)
	mediaClient := client.NewMediaClient(cfg.MediaGRPCURL)

	// ---- 业务装配 ----
	mux := http.NewServeMux()
	history.Register(mux, gormDB, mediaClient)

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
