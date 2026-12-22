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

	"github.com/bukahou/geass/internal/history"
	"github.com/bukahou/geass/internal/history/config"
	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/gormdb"
	otelx "github.com/bukahou/geass/pkg/otel"
	"github.com/bukahou/geass/pkg/server"

	// _ import 触发 nethttp 实现注册到 Registry。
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
	slog.Info("history 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"media_grpc_url", cfg.MediaGRPCURL,
		"server_kind", cfg.ServerKind,
	)

	// ---- 基础设施 ----
	gormDB, closeDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		return 1
	}
	defer closeDB()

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
		return 1
	}
	return 0
}
