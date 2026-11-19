// Command admin 启动 admin 服务进程 (管理后台后端, CQRS 读侧)。
//
// 跟其余六个服务的差异:
//   - 端口 9006
//   - 直连 TiDB【只读用户】(geass_admin_ro), 不调任何领域服务
//   - 额外连 media 的 Redis (清缓存/看状态), 连不上则降级 —— 分析功能不受影响
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/bukahou/geass/internal/admin"
	"github.com/bukahou/geass/internal/admin/config"
	"github.com/bukahou/geass/pkg/cache"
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
	gormDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		return 1
	}

	// 缓存运维是附属能力: Redis 挂了只失去"清缓存/状态页", 分析照常。
	// 但配置写错要立刻炸 (跟 media 同一策略, 理由见 cmd/media/main.go)。
	mediaCache, cacheReady, err := buildCache(cfg)
	if errors.Is(err, cache.ErrUnavailable) {
		slog.Error("Redis 连接失败, 缓存运维功能暂不可用 —— 分析功能不受影响", "err", err)
	} else if err != nil {
		slog.Error("缓存【配置错误】, 拒绝启动 (这不会自愈, 需修配置)", "cache", cfg.Cache, "err", err)
		return 1
	}
	defer func() { _ = mediaCache.Close() }()

	// ---- 业务装配 ----
	mux := http.NewServeMux()
	admin.Register(mux, gormDB, mediaCache, cacheReady)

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

// buildCache 返回 (cache, 是否真连上, err)。
// ErrUnavailable 时返回 noop + false —— service 层据 false 区分"清了 0 个"与"清不了"。
func buildCache(cfg config.Config) (cache.Cache, bool, error) {
	switch cfg.Cache {
	case "redis-sentinel":
		c, err := cache.NewRedisSentinelCache(cfg.RedisMasterName, cfg.RedisSentinelAddrs, cfg.RedisDB)
		if err != nil {
			return cache.NewNoopCache(), false, err
		}
		return c, true, nil
	case "redis":
		c, err := cache.NewRedisCache(cfg.RedisURL)
		if err != nil {
			return cache.NewNoopCache(), false, err
		}
		return c, true, nil
	case "noop", "":
		return cache.NewNoopCache(), false, nil
	default:
		return cache.NewNoopCache(), false, fmt.Errorf("不支持的 cache 实现: %s", cfg.Cache)
	}
}
