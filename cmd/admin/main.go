// Command admin 启动 admin 服务进程 (管理后台后端)。
//
// 跟其余六个服务的差异:
//   - 端口 9006
//   - 直连 TiDB, 不调任何领域服务; 写的只有作品资料与标签、画质标记、操作记录, 其余的表只读
//   - 额外连 media 的 Redis (改完资料后清缓存 / 看状态), 连不上则降级 —— 其余功能不受影响
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/bukahou/geass/internal/admin"
	"github.com/bukahou/geass/internal/admin/config"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/gormdb"
	otelx "github.com/bukahou/geass/pkg/otel"
	"github.com/bukahou/geass/pkg/redistarget"
	"github.com/bukahou/geass/pkg/server"

	// _ import 触发 nethttp 实现注册到 Registry。
	_ "github.com/bukahou/geass/pkg/server/nethttp"
)

func main() { os.Exit(run()) }

// run 装配并运行服务, 返回进程退出码。
// ⚠️ 失败时 return 而不是 os.Exit: os.Exit 不执行 defer, OTel 缓冲区里最后的 span 与日志 (往往正是错误现场) 会丢。
func run() int {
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
	slog.Info("admin 服务启动中",
		"grpc_port", cfg.GRPCPort,
		"cache", cfg.Cache,
		"server_kind", cfg.ServerKind,
	)

	// ---- 基础设施 ----
	gormDB, closeDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		return 1
	}
	defer closeDB()

	// 缓存运维是附属能力: 没配 / 连不上只影响「清缓存 / 状态页」, 分析照常。
	// 配了连不上时带重连继续, Redis 恢复后无需重启即可清缓存; 配置写错拒绝启动。
	mediaCache, cacheEnabled, err := cache.OpenOptional(redistarget.Target{
		Kind: cfg.Cache, URL: cfg.RedisURL,
		MasterName: cfg.RedisMasterName, SentinelAddrs: cfg.RedisSentinelAddrs, DB: cfg.RedisDB,
	}, "admin 缓存运维")
	if err != nil {
		slog.Error("缓存配置错误, 拒绝启动", "cache", cfg.Cache, "err", err)
		return 1
	}
	defer func() { _ = mediaCache.Close() }()

	// ---- 业务装配 ----
	mux := http.NewServeMux()
	admin.Register(mux, gormDB, mediaCache, cacheEnabled, cfg.CacheTTL, cfg.MediaCDNBaseURL)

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
