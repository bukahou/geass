// Command library 启动 library 服务进程。
//
// 跟 cmd/history / cmd/favorite 结构对称, 区别:
//   - 端口 9007
//   - 它【调下游】(media / history / favorite), 所以比其它 L2 服务多三个 client
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/bukahou/geass/internal/library"
	libclient "github.com/bukahou/geass/internal/library/client"
	"github.com/bukahou/geass/internal/library/config"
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
	slog.Info("library 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"media_grpc_url", cfg.MediaGRPCURL,
		"history_grpc_url", cfg.HistoryGRPCURL,
		"favorite_grpc_url", cfg.FavoriteGRPCURL,
		"server_kind", cfg.ServerKind,
	)

	// ---- 基础设施 ----
	gormDB, closeDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		return 1
	}
	defer closeDB()

	// ⭐ 三个只读下游: 最新集数 / 已看集数 / 收藏 (auto 片单用)。
	episodes := libclient.NewEpisodeClient(cfg.MediaGRPCURL)
	watched := libclient.NewWatchedClient(cfg.HistoryGRPCURL)
	favorites := libclient.NewFavoriteClient(cfg.FavoriteGRPCURL)
	// ⭐ 音声组合筛选的三路素材: 目录 / 播放记录 / 收藏与评分。
	voice := library.VoiceSources{
		Catalog:  libclient.NewVoiceCatalogClient(cfg.MediaGRPCURL),
		Progress: libclient.NewVoiceProgressClient(cfg.HistoryGRPCURL),
		Marks:    libclient.NewVoiceMarkClient(cfg.FavoriteGRPCURL),
	}

	// ---- 业务装配 ----
	mux := http.NewServeMux()
	library.Register(mux, gormDB, episodes, watched, favorites, voice)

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
