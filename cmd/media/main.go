// Command media 启动 media 服务进程。
//
// 仅做 4 件事 (装配蓝图):
//  1. 加载配置 (env → MediaConfig)
//  2. 初始化基础设施 (GORM + URLBuilder)
//  3. 调 media.RegisterAllHandlers 装配业务到 mux (各资源自治注册, 见 internal/media/server.go)
//  4. 启动 HTTP server + 优雅关停 (pkg/server Facade + Registry)
//
// server 实现选择 (跟 database/sql 风格一致):
//   - 默认 (env GEASS_MEDIA_SERVER_KIND=nethttp 或不设置): 用 net/http
//   - 切换其他: env 改成 "echo" / "chi" / "gin", 并加对应 _ import (见下方注释)
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/bukahou/geass-v3/internal/media"
	"github.com/bukahou/geass-v3/internal/media/config"
	"github.com/bukahou/geass-v3/internal/media/shared"
	"github.com/bukahou/geass-v3/pkg/gormdb"
	otelx "github.com/bukahou/geass-v3/pkg/otel"
	"github.com/bukahou/geass-v3/pkg/server"

	// _ import 触发各 server 实现包的 init() 注册到 Registry。
	// 当前 media 用 nethttp, 想换其他实现取消对应行的注释 (一般 prod 也只用 nethttp)。
	_ "github.com/bukahou/geass-v3/pkg/server/nethttp"
	// _ "github.com/bukahou/geass-v3/pkg/server/echo"
	// _ "github.com/bukahou/geass-v3/pkg/server/chi"
	// _ "github.com/bukahou/geass-v3/pkg/server/gin"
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
	slog.Info("media 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"cdn_base_url", cfg.CDNBaseURL,
		"server_kind", cfg.ServerKind,
	)

	// ---- 基础设施 ----
	gormDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		os.Exit(1)
	}
	urlBuilder := shared.NewURLBuilder(cfg.CDNBaseURL)

	// ---- 业务装配 (各资源自治, 见 internal/media/server.go) ----
	mux := http.NewServeMux()
	media.RegisterAllHandlers(mux, gormDB, urlBuilder)

	// ---- 启动 + 优雅关停 (Facade + Registry, env 字符串选实现) ----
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
