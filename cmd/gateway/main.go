// Command gateway 启动 gateway 服务 — 唯一公网入口。
//
// 路由:
//
//	HTTP 请求
//	    ├─ /api/v2/*  →  CORS → REST 验签 → v2 BFF (Connect client 调下游 → 映射成契约 DTO)
//	    ├─ /api/*     →  CORS → REST 验签 → v1 BFF (冻结)
//	    ├─ /health
//	    └─ 其余       →  404
//
// ⛔ 下游 RPC 不对外: 2026-09-30 删除了「旧 Connect 透传」(见 mux 装配处的说明)。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/bukahou/geass/internal/gateway"
	"github.com/bukahou/geass/internal/gateway/account"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/config"
	"github.com/bukahou/geass/internal/gateway/middleware"
	gatewayv2 "github.com/bukahou/geass/internal/gateway/v2"
	otelx "github.com/bukahou/geass/pkg/otel"
	"github.com/bukahou/geass/pkg/server"
	"github.com/bukahou/gokit/localauth"
	"github.com/bukahou/gokit/localauth/redisstore"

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
	slog.Info("gateway 服务启动中",
		"http_port", cfg.HTTPPort,
		"server_kind", cfg.ServerKind,
		"auth_url", cfg.AuthURL,
		"cors_origins", cfg.CORSOrigins(),
	)

	// ---- 客户端 ----
	authClient := client.NewAuthClient(cfg.AuthURL)             // 调 auth.Verify (验签中间件用)
	mediaClients := client.NewMediaClients(cfg.MediaURL)        // 调 media 下游 (BFF 用)
	userClients := client.NewUserClients(cfg.UserURL)           // 调 user 下游 (登录/注册等 BFF 用)
	adminClient := client.NewAdminClient(cfg.AdminURL)          // 调 admin 下游 (管理后台分析/运维)
	favoriteClient := client.NewFavoriteClient(cfg.FavoriteURL) // 调 favorite 下游
	libraryClient := client.NewLibraryClient(cfg.LibraryURL)    // 调 library 下游 (仅 v2)
	historyClient := client.NewHistoryClient(cfg.HistoryURL)    // 调 history 下游

	// ---- 第三方登录 (akasha) ----
	// 配置不全时【不启用】而非报错: 开发环境常常只跑后端不接 akasha,
	// 那时缺配置是正常状态, 不该让整个网关起不来。
	// 但配置【全了却连不上】必须启动失败 —— 那是配错了, 拖到用户点登录才暴露更糟。
	var oidcHandler *account.OIDCHandler
	oidcCfg := account.OIDCConfig{
		Issuer:          cfg.AkashaIssuer,
		ClientID:        cfg.AkashaClientID,
		ClientSecret:    cfg.AkashaClientSecret,
		RedirectURL:     cfg.AkashaRedirectURL,
		CookieSecret:    cfg.AkashaCookieSecret,
		CookieSecure:    cfg.AkashaCookieSecure,
		FrontendBaseURL: cfg.FrontendBaseURL,
	}
	if oidcCfg.Enabled() {
		// ⚠️ 【不因 akasha 不可用而退出】。
		//
		// akasha 在这个系统里是"登录页上的一个额外按钮", 不是 geass 的依赖 ——
		// 各应用保留自己完整的本地密码登录, 不接 akasha 也能独立运行。
		// 让 geass 因为它没起就退出, 等于把可选增强变成了硬依赖:
		// 那时受影响的不是"第三方登录不能用", 而是整个站点起不来。
		//
		// 构造函数内部会试一次并记日志; 拉不到就懒初始化, akasha 一起来就自动可用。
		oidcHandler = account.NewOIDCHandler(context.Background(), oidcCfg, userClients, slog.Default())
	} else {
		slog.Info("akasha 第三方登录未配置, 相关端点不注册")
	}

	// 权限查询 (经 user 服务, 下游有缓存): REST 门禁中间件、v1 与 v2 BFF 共用一个
	permissionClient := client.NewPermissionClient(userClients)

	// ---- 新路: 对外 REST BFF ----
	bff := gateway.NewBFFHandler(mediaClients, userClients, favoriteClient, historyClient, adminClient, permissionClient, oidcHandler, slog.Default())

	// ---- 中间件 ----
	corsMW := middleware.NewCORS(cfg.CORSOrigins())
	// REST (/api/*) 验签 + 权限门禁:
	// 公开前缀放行 / 成人前缀需 content:adult / admin 前缀需 user:manage / 其余需登录。
	//
	// ⚠️ 权限不在 token 里, 命中受限前缀时现查 (下游有 Redis 缓存)。
	// ---- 吊销纪元 (批次三 D1) ----
	//
	// ⚠️ 构造失败【直接退出】而不是降级: 配了 redis 却连不上是部署错误。
	// ⛔ 静默退化成"永远放行"的话, 改密/封禁会悄悄变回"最长 900 秒后生效",
	// 而表现与一切正常完全一样。
	//
	// ⭐ 运行期故障才 fail-open —— 启动期配错要响。两个时刻, 两种责任人。
	revocationStore, err := buildRevocationStore(cfg)
	if err != nil {
		slog.Error("装配吊销纪元失败", "store", cfg.RevocationStore, "err", err)
		return 1
	}
	revocationChecker := localauth.NewRevocationChecker(revocationStore,
		localauth.WithRevocationAudit(revocationAuditToSlog))
	slog.Info("吊销纪元已装配",
		"store", cfg.RevocationStore,
		"enabled", revocationChecker.Enabled(),
		"prefix", cfg.RevocationKeyPrefix,
		"ttl", cfg.RevocationTTL.String())
	// 安全开关取了较弱的一边时说清代价 (部署有意如此时也照常启动)
	if !revocationChecker.Enabled() {
		slog.Warn("吊销纪元未启用: 改密、封禁、登出对已签发的 access token 要等它过期才生效")
	}
	if !cfg.AkashaCookieSecure {
		slog.Warn("第三方登录的 cookie 未设 Secure 标志: 只应出现在本地 http 开发")
	}

	restAuthMW := middleware.NewRESTAuth(
		authClient,
		permissionClient,
		cfg.RESTPublicPathList(),
		cfg.RESTPublicPrefixList(),
		cfg.RESTRolePrefixList(),
		cfg.RESTAdminPrefixList(),
		slog.Default(),
		middleware.WithRevocationChecker(revocationChecker),
		middleware.WithOptionalAuthPrefixes(cfg.RESTOptionalAuthPrefixList()),
	)

	// ---- 顶层 mux: 只有 /api/* (REST BFF) 与 /health ----
	//
	// ⛔ 2026-09-30 删除了「旧 Connect 透传」(原先挂在 "/" 上, 把下游 RPC 原样转发出去)。
	// 它让 auth.v1.AuthService/Sign (任意签发 JWT)、user.v1.AuthService/LoginWithIdentity
	// (凭第三方标识直接登录) 与 media.* (含成人内容) 在公网【不验签】可达 —— 规范检查实测 dev 可打通。
	// 删除前确认过没有调用方: iOS 源码 / 契约 / 生成代码均无 Connect 路径, prod 近两天打到透传的请求全部失败。
	// ⚠️ 不要再加回"兜底转发"路由: 对外只暴露契约里声明过的 REST 端点, 下游 RPC 只在集群内可达。
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	// ⭐ v2 与 v1 并行。Go 1.22+ ServeMux 按【最长前缀】匹配,
	// 所以 /api/v2/... 落到 v2, 其余落到 v1 —— ⛔ 无需任何路径判断。
	// 两者共用【同一个】restAuthMW 实例: 验签 / 权限 / 成人门禁 / 伪造头剥离同一套。
	bffV2 := gatewayv2.NewHandler(mediaClients, historyClient, favoriteClient, libraryClient,
		userClients.User, permissionClient, gateway.ErrorWriters(), slog.Default())
	mux.Handle("/api/v2/", corsMW(restAuthMW.Handler(bffV2))) // v2 BFF
	mux.Handle("/api/", corsMW(restAuthMW.Handler(bff)))      // v1 BFF (冻结)
	mux.Handle("/api-old/", corsMW(restAuthMW.Handler(bff)))  // 废弃端点观察期路径 (契约已迁 /api-old, 删除时此行一并删)

	// ---- 启动 + 优雅关停 ----
	// 最外层先限量 (请求体上限 + 每请求时限), 再进 CORS 与验签
	limits := middleware.NewRequestLimits(cfg.MaxRequestBody, cfg.RequestTimeout)
	slog.Info("请求限量已装配", "max_request_body", cfg.MaxRequestBody, "request_timeout", cfg.RequestTimeout.String())

	if err := server.Run(
		context.Background(),
		server.Config{Addr: cfg.HTTPPort},
		limits(mux),
		server.WithKind(server.Kind(cfg.ServerKind)),
	); err != nil {
		slog.Error("服务运行失败", "err", err)
		return 1
	}
	return 0
}

// buildRevocationStore 按配置选实现 (Registry 风格, 与 media 的 buildCache 同构)。
//
// ⚠️ 返回 nil 是合法的("none") —— 那表示不启用, 退化成只靠 access TTL 兜底。
// ⛔ 但它与"构造失败"是两回事: 前者是选择, 后者是错误。
func buildRevocationStore(cfg config.Config) (localauth.RevocationStore, error) {
	switch cfg.RevocationStore {
	case "", "none":
		return nil, nil
	case "redis":
		return redisstore.NewRedisRevocationStore(
			cfg.RevocationRedisURL, cfg.RevocationKeyPrefix, cfg.RevocationTTL)
	case "redis-sentinel":
		return redisstore.NewRedisSentinelRevocationStore(
			cfg.RevocationRedisMaster, cfg.RevocationRedisSentinels, cfg.RevocationRedisDB,
			cfg.RevocationKeyPrefix, cfg.RevocationTTL)
	default:
		return nil, fmt.Errorf("不支持的 RevocationStore: %s", cfg.RevocationStore)
	}
}

// revocationAuditToSlog 把降级事件记成【可计数】的结构化日志。
//
// ⚠️ 全仓没有 metrics 设施, 所以"可计数"就落在 event 字段上 ——
// 按分钟聚合 event=session.revocation_check_unavailable 即出曲线。
// ⭐ 将来接 metrics 时在这里加一个 counter 即可, 调用方零改动。
func revocationAuditToSlog(ctx context.Context, e localauth.AuditEvent) {
	slog.WarnContext(ctx, "吊销纪元查询不可用, 已放行 (fail-open)",
		"event", string(e.Kind), "user_id", e.UserID, "detail", e.Detail)
}
