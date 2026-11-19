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
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/bukahou/geass/internal/media"
	"github.com/bukahou/geass/internal/media/config"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/gormdb"
	otelx "github.com/bukahou/geass/pkg/otel"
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
	gormDB, err := gormdb.NewGormDB(cfg.DBDSN)
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		return 1
	}
	urlBuilder := shared.NewURLBuilder(cfg.CDNBaseURL)

	// ---- cache.Cache 选实现 (按 env, Registry 风格) ----
	// 缓存是【加速器】而非依赖: Redis 挂了服务照常提供内容, 只是每次直连数据库。
	// 唯独配置写错要立刻炸 —— 那是部署事故, 不会自愈, 且静默降级会让人以为缓存在工作。
	queryCache, err := buildCache(cfg)
	if errors.Is(err, cache.ErrUnavailable) {
		slog.Error("Redis 连接失败, 缓存暂不可用 —— 服务照常启动, 查询将直连数据库; "+
			"go-redis 会后台重连, Redis 恢复后缓存自动生效, 无需重启",
			"cache", cfg.Cache, "err", err)
	} else if err != nil {
		slog.Error("查询缓存【配置错误】, 拒绝启动 (这不会自愈, 需修配置)", "cache", cfg.Cache, "err", err)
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

// buildCache 按 env 选缓存实现 (Registry 风格, 与 user 服务的 buildVerificationStore 同构)。
//
// 默认 noop —— 本地开发不该被迫先起 Redis, 且 noop 与真实缓存走【同一条代码路径】,
// 而不是靠 if 分支绕开缓存逻辑 (那样本地跑到的是另一条路, 线上才第一次执行缓存代码)。
func buildCache(cfg config.Config) (cache.Cache, error) {
	switch cfg.Cache {
	case "redis-sentinel":
		return cache.NewRedisSentinelCache(cfg.RedisMasterName, cfg.RedisSentinelAddrs, cfg.RedisDB)
	case "redis":
		return cache.NewRedisCache(cfg.RedisURL)
	case "noop", "":
		return cache.NewNoopCache(), nil
	default:
		return nil, fmt.Errorf("不支持的 cache 实现: %s", cfg.Cache)
	}
}
