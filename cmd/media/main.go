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

	"github.com/bukahou/geass/internal/media"
	"github.com/bukahou/geass/internal/media/config"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/gormdb"
	otelx "github.com/bukahou/geass/pkg/otel"
	"github.com/bukahou/geass/pkg/redistarget"
	"github.com/bukahou/geass/pkg/server"

	// _ import 触发各 server 实现包的 init() 注册到 Registry。
	// 当前 media 用 nethttp, 想换其他实现取消对应行的注释 (一般 prod 也只用 nethttp)。
	_ "github.com/bukahou/geass/pkg/server/nethttp"
	// _ "github.com/bukahou/geass/pkg/server/echo"
	// _ "github.com/bukahou/geass/pkg/server/chi"
	// _ "github.com/bukahou/geass/pkg/server/gin"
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
	slog.Info("media 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"cdn_base_url", cfg.CDNBaseURL,
		"server_kind", cfg.ServerKind,
		"cache", cfg.Cache,
		"cache_ttl", cfg.CacheTTL.String(),
	)

	// ---- 基础设施 ----
	gormDB, closeDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		return 1
	}
	defer closeDB()
	urlBuilder := shared.NewURLBuilder(cfg.CDNBaseURL)

	// ---- 查询缓存 (可选: 没配不用, 配了连不上带重连继续, 配置写错拒绝启动) ----
	queryCache, _, err := cache.OpenOptional(redistarget.Target{
		Kind: cfg.Cache, URL: cfg.RedisURL,
		MasterName: cfg.RedisMasterName, SentinelAddrs: cfg.RedisSentinelAddrs, DB: cfg.RedisDB,
	}, "media 查询缓存")
	if err != nil {
		slog.Error("查询缓存配置错误, 拒绝启动", "cache", cfg.Cache, "err", err)
		return 1
	}
	defer func() { _ = queryCache.Close() }()

	// ---- 业务装配 (各资源自治, 见 internal/media/server.go) ----
	mux := http.NewServeMux()
	media.RegisterAllHandlers(mux, gormDB, urlBuilder, queryCache, cfg.CacheTTL)

	// ---- 启动 + 优雅关停 (Facade + Registry, env 字符串选实现) ----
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
