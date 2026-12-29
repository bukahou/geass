// Command gateway 启动 gateway 服务 — 唯一公网入口。
//
// 路由:
//
//	HTTP 请求
//	    ├─ /api/v2/*  →  CORS → REST 验签 → 契约校验 → v2 BFF (Connect client 调下游 → 映射成契约 DTO)
//	    ├─ /api/*     →  CORS → REST 验签 → 登录 (/api/auth/*)
//	    ├─ /health 与 /grpc.health.v1.Health/*  →  pkg/server 统一的健康检查
//	    └─ 其余       →  404
//
// ⛔ 下游 RPC 不对外: 2026-09-30 删除了「旧 Connect 透传」(见 mux 装配处的说明)。
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	contract "github.com/bukahou/geass/api/openapi"
	"github.com/bukahou/geass/internal/gateway"
	"github.com/bukahou/geass/internal/gateway/account"
	"github.com/bukahou/geass/internal/gateway/authlimit"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/config"
	"github.com/bukahou/geass/internal/gateway/contractcheck"
	"github.com/bukahou/geass/internal/gateway/keywordguard"
	"github.com/bukahou/geass/internal/gateway/middleware"
	"github.com/bukahou/geass/internal/gateway/testroutes"
	gatewayv2 "github.com/bukahou/geass/internal/gateway/v2"
	otelx "github.com/bukahou/geass/pkg/otel"
	"github.com/bukahou/geass/pkg/redistarget"
	"github.com/bukahou/geass/pkg/revocationstore"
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
	adminClient := client.NewAdminClient(cfg.AdminURL)          // 调 admin 下游 (管理后台)
	favoriteClient := client.NewFavoriteClient(cfg.FavoriteURL) // 调 favorite 下游
	libraryClient := client.NewLibraryClient(cfg.LibraryURL)    // 调 library 下游 (仅 v2)
	historyClient := client.NewHistoryClient(cfg.HistoryURL)    // 调 history 下游

	// ---- 第三方登录 ----
	socialLogin, err := newSocialLogin(cfg, userClients)
	if err != nil {
		slog.Error("第三方登录装配失败, 拒绝启动", "mode", cfg.SocialLogin, "err", err)
		return 1
	}

	// 权限查询 (经 user 服务, 下游有缓存): REST 门禁中间件与 v2 BFF 共用一个
	permissionClient := client.NewPermissionClient(userClients)

	// 搜索的长度与频率守门 (带关键词的接口都在 v2)
	keywordGuard := keywordguard.NewGuard(cfg.SearchPerMinute, cfg.SearchBurst)
	slog.Info("搜索限流已装配", "per_minute", cfg.SearchPerMinute, "burst", cfg.SearchBurst)

	// ---- 登录 ----
	bff := gateway.NewBFFHandler(userClients, socialLogin, slog.Default())

	// ---- 中间件 ----
	corsMW := middleware.NewCORS(cfg.CORSOrigins())
	// REST (/api/*) 验签 + 权限门禁:
	// 公开前缀放行 / 成人前缀需 content:adult / admin 前缀需 user:manage / 其余需登录。
	//
	// ⚠️ 权限不在 token 里, 命中受限前缀时现查 (下游有 Redis 缓存)。
	// ---- 吊销纪元 (批次三 D1) ----
	//
	// Redis 可选 (见 pkg/revocationstore): 没配不启用; 配置写错拒绝启动;
	// 配了但连不上 → 照常启动, 连上前判定放行并逐次留痕 (event=session.revocation_check_unavailable),
	// 改密 / 封禁 / 登出对已签发 access token 退回「最长一个 access TTL 后生效」, 连上后自动恢复。
	backgroundCtx, stopBackground := context.WithCancel(context.Background())
	defer stopBackground()
	epochs, err := revocationstore.OpenOptional(backgroundCtx, redistarget.Target{
		Kind: cfg.RevocationStore, URL: cfg.RevocationRedisURL,
		MasterName: cfg.RevocationRedisMaster, SentinelAddrs: cfg.RevocationRedisSentinels, DB: cfg.RevocationRedisDB,
	}, cfg.RevocationKeyPrefix)
	if err != nil {
		slog.Error("吊销纪元配置错误, 拒绝启动", "store", cfg.RevocationStore, "err", err)
		return 1
	}
	revocationOptions := []localaccount.RevocationOption{localaccount.WithRevocationEvents(logRevocationEvent)}
	// 安全开关取了较弱的一边时说清代价 (部署有意如此时也照常启动); 只在这里说一次, 不逐个请求报
	if epochs == nil {
		slog.Warn("吊销纪元未启用: 改密、封禁、登出对已签发的 access token 要等它过期才生效")
		revocationOptions = nil
	}
	revocationChecker := localaccount.NewRevocationChecker(epochs, revocationOptions...)
	slog.Info("吊销纪元已装配",
		"store", cfg.RevocationStore, "enabled", epochs != nil, "prefix", cfg.RevocationKeyPrefix)
	if cfg.SocialLogin == account.SocialLoginAkasha && !cfg.AkashaCookieSecure {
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
	if open := restAuthMW.OpenPrivatePaths(); len(open) > 0 {
		slog.Error("私密内容的路径没有被权限前缀拦住, 没有权限也能看: 把它们补进 GEASS_GATEWAY_REST_ROLE_PREFIXES",
			"event", "gateway.private_path_open", "paths", open)
	}

	// ---- 顶层 mux: 只有 /api/* (REST BFF) ----
	//
	// ⛔ 2026-09-30 删除了「旧 Connect 透传」(原先挂在 "/" 上, 把下游 RPC 原样转发出去)。
	// 它让 auth.v1.AuthService/Sign (任意签发 JWT)、user.v1.AuthService/LoginWithIdentity
	// (凭第三方标识直接登录) 与 media.* (含成人内容) 在公网【不验签】可达 —— 规范检查实测 dev 可打通。
	// 删除前确认过没有调用方: iOS 源码 / 契约 / 生成代码均无 Connect 路径, prod 近两天打到透传的请求全部失败。
	// ⚠️ 不要再加回"兜底转发"路由: 对外只暴露契约里声明过的 REST 端点, 下游 RPC 只在集群内可达。
	// 健康检查 (gRPC 健康协议与 GET /health) 由 pkg/server 统一挂在最外层, 这里不再单写。
	mux := http.NewServeMux()
	// ⭐ Go 1.22+ ServeMux 按【最长前缀】匹配, 所以 /api/v2/... 落到 v2,
	// 其余 /api/... 落到登录 —— ⛔ 无需任何路径判断。
	// 两者共用【同一个】restAuthMW 实例: 验签 / 权限 / 成人门禁 / 伪造头剥离同一套。
	bffV2 := gatewayv2.NewHandler(mediaClients, historyClient, favoriteClient, libraryClient,
		userClients.User, adminClient, permissionClient, gateway.ErrorWriters(), keywordGuard, slog.Default())
	// 按契约校验请求: 在鉴权之后、路由之前。只管 v2 —— /api/auth/* 虽也写在 v2 契约里, 但不在 v2 的路由里,
	// 字段规则由登录模块自己把关 (而且请求体是密码与令牌, 少一处经手)。
	contractCheck, err := contractcheck.New(contract.GatewayV2, cfg.ContractCheck, gateway.ErrorWriters().WriteError, slog.Default())
	if err != nil {
		slog.Error("按契约校验请求无法启用, 拒绝启动", "err", err)
		return 1
	}
	slog.Info("按契约校验请求已装配", "mode", cfg.ContractCheck, "enabled", contractCheck.Enabled())
	go contractCheck.Run(backgroundCtx)
	defer contractCheck.Flush() // 晚于 otelShutdown 登记 ⇒ 先于它执行, 最后一批计数能送出去

	// 可选登录的前缀响应随身份不同 ⇒ 一律 private, no-store (包在验签外面, 401 / 403 也带上)
	noStore := middleware.NewNoStoreForPrefixes(cfg.RESTOptionalAuthPrefixList())
	// 登录与已登录的人再交密码: 先限频率再往下走 (放在 CORS 里面, 浏览器才读得到 429 与 Retry-After)
	quotas := cfg.AuthQuotas()
	slog.Info("登录相关接口的限流已装配", "login", quotas.Login.String(), "registration", quotas.Registration.String(),
		"recovery", quotas.Recovery.String(), "social_start", quotas.SocialStart.String())
	authLimit := authlimit.Middleware(quotas, gateway.ErrorWriters().WriteError)
	// server.RecordRoute 在最前面向各自最内层的路由查出本请求的路由模板, 给服务端 span 命名
	// (GET /api/v2/browse/movie/{id}/related 而不是带编号的具体路径); 放在验签前面,
	// 被验签 / CORS 拒掉的请求也按模板归到对应接口。需配合下面 Run 的 WithRouteNames。
	mux.Handle("/api/v2/", server.RecordRoute(bffV2)(corsMW(noStore(authLimit(restAuthMW.Handler(contractCheck.Handler(bffV2))))))) // v2 BFF
	mux.Handle("/api/", server.RecordRoute(bff)(corsMW(authLimit(restAuthMW.Handler(bff)))))

	// 测试接口与业务接口分开: 都在 testroutes 里、都在 /debug/ 下, 默认不挂 (GEASS_GATEWAY_TEST_ROUTES_ENABLED)
	if paths := testroutes.RegisterIfEnabled(mux, cfg.TestRoutesEnabled); len(paths) > 0 {
		slog.Warn("测试接口已开放, 只应出现在测试环境", "paths", paths)
	}

	// ---- 启动 + 优雅关停 ----
	// 最外层先设安全响应头 (下面任何一层回的响应都带), 再限量 (请求体上限 + 每请求时限), 再进 CORS 与验签
	limits := middleware.NewRequestLimits(middleware.BodyLimits{
		Ordinary: cfg.MaxRequestBody, Admin: cfg.MaxAdminRequestBody, AdminPrefixes: cfg.RESTAdminPrefixList(),
	}, cfg.RequestTimeout)
	slog.Info("请求限量已装配", "max_request_body", cfg.MaxRequestBody, "max_admin_request_body", cfg.MaxAdminRequestBody, "request_timeout", cfg.RequestTimeout.String())

	if err := server.Run(
		context.Background(),
		server.Config{Addr: cfg.HTTPPort},
		middleware.SecurityHeaders(limits(mux)),
		server.WithKind(server.Kind(cfg.ServerKind)),
		server.WithRouteNames(),
	); err != nil {
		slog.Error("服务运行失败", "err", err)
		return 1
	}
	return 0
}

// newSocialLogin 按开关选第三方登录走哪条 (见 config.SocialLogin); 返回 nil = 走 akasha 但没配置, 相关地址不注册。
func newSocialLogin(cfg config.Config, userClients *client.UserClients) (gateway.RouteRegistrar, error) {
	slog.Info("第三方登录走哪条", "mode", cfg.SocialLogin)
	if cfg.SocialLogin == account.SocialLoginKernel {
		return account.NewSocialLoginForwarder(cfg.UserURL, cfg.FrontendBaseURL)
	}

	// 配置不全时【不启用】而非报错: 开发环境常常只跑后端不接 akasha,
	// 那时缺配置是正常状态, 不该让整个网关起不来。
	oidcCfg := account.OIDCConfig{
		Issuer:          cfg.AkashaIssuer,
		ClientID:        cfg.AkashaClientID,
		ClientSecret:    cfg.AkashaClientSecret,
		RedirectURL:     cfg.AkashaRedirectURL,
		CookieSecret:    cfg.AkashaCookieSecret,
		CookieSecure:    cfg.AkashaCookieSecure,
		FrontendBaseURL: cfg.FrontendBaseURL,
	}
	if !oidcCfg.Enabled() {
		slog.Info("akasha 第三方登录未配置, 相关端点不注册")
		return nil, nil
	}
	// ⚠️ 【不因 akasha 不可用而退出】: akasha 在这个系统里是"登录页上的一个额外按钮", 不是 geass 的依赖。
	// 构造函数内部会试一次并记日志; 拉不到就懒初始化, akasha 一起来就自动可用。
	return account.NewOIDCHandler(context.Background(), oidcCfg, userClients, slog.Default()), nil
}

// logRevocationEvent 把降级事件记成【可计数】的结构化日志。
//
// ⚠️ 全仓没有 metrics 设施, 所以"可计数"就落在 event 字段上 ——
// 按分钟聚合 event=session.revocation_check_unavailable 即出曲线。
// ⭐ 将来接 metrics 时在这里加一个 counter 即可, 调用方零改动。
func logRevocationEvent(ctx context.Context, e audit.Event) {
	slog.WarnContext(ctx, "吊销纪元查询不可用, 已放行 (fail-open)",
		"event", string(e.Kind), "user_id", string(e.UserID), "detail", e.Detail)
}
