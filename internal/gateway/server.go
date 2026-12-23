// server.go 装配 gateway 的 v1 BFF (对外 REST, 冻结) handler:
// /api/* → Connect client 调下游 → mapper 转 DTO。
//
// 装配机制 (Go struct embedding):
//
//	生成的 StrictServerInterface 由各 feature 包的 Handler 嵌入 bffServer 共同满足 (方法名不冲突)。
//
// 错误映射 (两层钩子统一成 Error{code,message} JSON):
//   - 参数绑定失败 (如 id 非数字)       → 400 invalid_argument
//   - handler 返回的下游 connect error  → 按 connect.Code 映射 HTTP status (中文 message 透传)
package gateway

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/gen/admin/v1/adminv1connect"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	gatewayapi "github.com/bukahou/geass/gen/openapi"
	"github.com/bukahou/geass/internal/gateway/account"
	"github.com/bukahou/geass/internal/gateway/admin"
	"github.com/bukahou/geass/internal/gateway/anime"
	"github.com/bukahou/geass/internal/gateway/av"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/clip"
	"github.com/bukahou/geass/internal/gateway/drama"
	"github.com/bukahou/geass/internal/gateway/favorite"
	"github.com/bukahou/geass/internal/gateway/history"
	"github.com/bukahou/geass/internal/gateway/keywordguard"
	"github.com/bukahou/geass/internal/gateway/movie"
	"github.com/bukahou/geass/internal/gateway/shared"
	"github.com/bukahou/geass/internal/gateway/tag"
	"github.com/bukahou/geass/internal/gateway/threed"
	"github.com/bukahou/geass/internal/gateway/uraanime"
	v2shared "github.com/bukahou/geass/internal/gateway/v2/shared"
	"github.com/bukahou/geass/pkg/server"
)

// 各 feature 的 handler 类型都叫 Handler, 直接嵌入会因字段同名冲突。
// 用类型别名给每个起不同的嵌入字段名 (别名嵌入时字段名取别名, 方法集照常提升)。
type (
	animeAPI    = anime.Handler
	dramaAPI    = drama.Handler
	tagAPI      = tag.Handler
	avAPI       = av.Handler
	uraanimeAPI = uraanime.Handler
	threedAPI   = threed.Handler
	clipAPI     = clip.Handler
	movieAPI    = movie.Handler
	accountAPI  = account.Handler
	adminAPI    = admin.Handler
	favoriteAPI = favorite.Handler
	historyAPI  = history.Handler
)

// bffServer 组合各 feature handler 成完整的 StrictServerInterface。
// 各 feature 的 Handler 实现各自那组方法 (方法名不冲突), 嵌入即补齐。
type bffServer struct {
	*animeAPI
	*dramaAPI
	*tagAPI
	*avAPI
	*uraanimeAPI
	*threedAPI
	*clipAPI
	*movieAPI
	*accountAPI
	*adminAPI
	*favoriteAPI
	*historyAPI
}

// NewBFFHandler 构造对外 REST BFF handler (挂在外层 mux 的 /api/ 子树)。
// oidc 可为 nil (未配置 akasha 时) —— 那两个端点就不注册, 前端点了会 404,
// 与"配置错了但端点还在"相比, 这个失败更直白。
//
// perms 用来在 ctx 里装权限解析器: v1 收藏 / 历史按调用者有没有 content:adult 决定门禁与列表范围。
//
// guard 是搜索的长度与频率守门, 与 v2 共用同一个 (次数算在一起)。
//
// 返回按完整路径模板注册了全部 v1 路由 (含手挂的第三方登录两条) 的 ServeMux ——
// 上层还拿它查请求落在哪条模板上, 用于给服务端 span 命名 (见 pkg/server.RecordRoute)。
func NewBFFHandler(media *client.MediaClients, user *client.UserClients, fav favoritev1connect.FavoriteServiceClient, hist historyv1connect.HistoryServiceClient, adminCli adminv1connect.AdminServiceClient, perms v2shared.PermissionSource, oidc *account.OIDCHandler, guard *keywordguard.Guard, logger *slog.Logger) *http.ServeMux {
	if logger == nil {
		logger = slog.Default()
	}

	srv := &bffServer{
		animeAPI:    anime.NewHandler(media),
		dramaAPI:    drama.NewHandler(media),
		tagAPI:      tag.NewHandler(media),
		avAPI:       av.NewHandler(media),
		uraanimeAPI: uraanime.NewHandler(media),
		threedAPI:   threed.NewHandler(media),
		clipAPI:     clip.NewHandler(media),
		movieAPI:    movie.NewHandler(media),
		accountAPI:  account.NewHandler(user),
		adminAPI:    admin.NewHandler(user, adminCli),
		favoriteAPI: favorite.NewHandler(fav),
		historyAPI:  history.NewHandler(hist),
	}

	// handler 返回的错误 (主要是下游 connect error): 按 code 映射 HTTP status。
	//
	// 错误分层见 error_response.go —— 对外给用户能看懂且不含内部细节的文案,
	// 对内把原始错误完整记进日志, 两者用 traceId 关联。
	respErr := func(w http.ResponseWriter, r *http.Request, err error) {
		status, code := mapConnectCode(connect.CodeOf(err))
		traceID := traceIDFromContext(r.Context())
		if status >= http.StatusInternalServerError {
			// 原始错误【只到这里为止】: 下面写给客户端的是固定文案。
			logger.ErrorContext(r.Context(), "BFF 下游调用失败",
				"path", r.URL.Path, "code", code, "err", err)
			writeErrorJSON(w, status, code, userMessage(status, err), traceID)
			return
		}
		// 4xx 不带 traceId: 客户端问题 (参数错/未登录/资源不存在) 不需要运维介入,
		// 给了反而是噪声。
		writeErrorJSON(w, status, code, userMessage(status, err), "")
	}
	// 参数绑定失败 (query/path/body 解析): 一律 400。
	//
	// ⚠️ 不能写 err.Error() —— 那是 Go 运行时文本, 实测会泄漏内部 struct 名与字段类型:
	//   "can't decode JSON body: json: cannot unmarshal string into
	//    Go struct field AnimeDetailInput.id of type int64"
	// 而前端是 setError(e.message) 原样显示给用户的。
	bindErr := func(w http.ResponseWriter, r *http.Request, err error) {
		logger.DebugContext(r.Context(), "请求参数绑定失败", "path", r.URL.Path, "err", err)
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", bindErrorMessage(err), "")
	}

	// ⭐ v2 复用同一对错误处理器 —— 两版的错误形状必须一致,
	// 否则客户端要为 /api/ 与 /api/v2/ 各写一份处理。
	sharedErrs = &errWriters{resp: respErr, bind: bindErr}

	strictSI := gatewayapi.NewStrictHandlerWithOptions(
		srv,
		[]gatewayapi.StrictMiddlewareFunc{forwardMetadata(perms), guardKeyword(guard)},
		gatewayapi.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  bindErr,
			ResponseErrorHandlerFunc: respErr,
		},
	)

	// 第三方登录的两个端点手工挂在 BaseRouter 上, 不走 oapi-codegen ——
	// 它们是浏览器导航 (302 + Set-Cookie + 读 cookie), 而 StrictServerInterface
	// 的签名是 (ctx, RequestObject), 拿不到 *http.Request 也就读不了 cookie。
	// 规格里为此专门写了说明 (见 api/openapi/gateway.yaml 顶部)。
	mux := http.NewServeMux()
	if oidc != nil {
		oidc.Register(mux)
	}

	gatewayapi.HandlerWithOptions(strictSI, gatewayapi.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: bindErr,
	})
	return mux
}

// forwardMetadata 是 strict 中间件: 把 gateway 验签注入的 X-User-Id 等 header
// 从 *http.Request 取出, 存进 ctx, 供 handler 经 client.NewMediaRequest 透传给下游。
// 同时解析客户端真实来源 IP (见 shared.WithClientIP), 并装上权限解析器 (惰性, 只有问权限的 handler 才查)。
func forwardMetadata(perms v2shared.PermissionSource) gatewayapi.StrictMiddlewareFunc {
	return func(f gatewayapi.StrictHandlerFunc, _ string) gatewayapi.StrictHandlerFunc {
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			ctx = client.WithForwardedMetadata(ctx, r.Header)
			ctx = v2shared.WithPermissions(ctx, r.Header, perms)
			// 真实来源 IP 也在这里解析一次 —— 只有这一跳手里有原始 HTTP 头,
			// 而跑登录守卫的 user 服务隔着一次 RPC。解析失败存空串, 下游降级。
			ctx = shared.WithClientIP(ctx, r)
			// User-Agent 同理: 建会话时解析成"Chrome · macOS"给登录设备页展示 (只展示, 不做安全判断)
			ctx = shared.WithUserAgent(ctx, r)
			return f(ctx, w, r, request)
		}
	}
}

// guardKeyword 是 strict 中间件: 带关键词的请求先过 keywordguard, 被拒的不走到处理函数。
func guardKeyword(guard *keywordguard.Guard) gatewayapi.StrictMiddlewareFunc {
	return func(f gatewayapi.StrictHandlerFunc, _ string) gatewayapi.StrictHandlerFunc {
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			if err := guard.Check(ctx, w, r, request); err != nil {
				return nil, err
			}
			return f(ctx, w, r, request)
		}
	}
}

// mapConnectCode 把下游 connect.Code 映射成 (HTTP status, 对外错误码字符串)。
func mapConnectCode(code connect.Code) (int, string) {
	switch code {
	case connect.CodeNotFound:
		return http.StatusNotFound, "not_found"
	case connect.CodeFailedPrecondition:
		// 412: 请求本身合法, 但当前状态不允许 (如: 改邮箱必须先走验证流程)。
		// ⭐ 与 400 分开 —— 前端要据此走不同的引导, 不是让用户"检查输入"。
		return http.StatusPreconditionFailed, "failed_precondition"
	case connect.CodeInvalidArgument:
		return http.StatusBadRequest, "invalid_argument"
	case connect.CodeUnauthenticated:
		return http.StatusUnauthorized, "unauthenticated"
	case connect.CodePermissionDenied:
		return http.StatusForbidden, "permission_denied"
	case connect.CodeAlreadyExists:
		return http.StatusConflict, "already_exists"
	case connect.CodeResourceExhausted:
		// 429: 发码限流 (地址 3/10min + 60s 冷却, IP 20/h) 与搜索太频繁 (见 keywordguard)。前端据此提示"稍后再试"。
		return http.StatusTooManyRequests, "too_many_requests"
	case connect.CodeUnavailable:
		return http.StatusServiceUnavailable, "unavailable"
	case connect.CodeDeadlineExceeded:
		return http.StatusGatewayTimeout, "deadline_exceeded"
	case connect.CodeCanceled:
		// 499: 调用方 (浏览器跳页 / 关标签) 在拿到响应前走了 —— 下游的 connect client
		// 已经正确报成 canceled, 这里照实翻译。⛔ 不能落到 default 的 500:
		// 那会把一次正常的跳页记成 ERROR (2026-10-19 生产: 一次跳页 18 条)。
		// 499 与 Connect 协议对 canceled 的 HTTP 映射一致; 响应已无人接收, 只影响日志与指标。
		return server.StatusClientClosedRequest, "canceled"
	default:
		return http.StatusInternalServerError, "internal"
	}
}

// writeErrorJSON 写统一错误响应 Error{code,message,traceId?}。
//
// traceID 为空时字段被 omitempty 略去 —— 本地开发未启用 OTel 时不会出现空字段。
func writeErrorJSON(w http.ResponseWriter, status int, code, message, traceID string) {
	body := gatewayapi.Error{Code: code, Message: message}
	if traceID != "" {
		body.TraceId = &traceID
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// errWriters 把 v1 的错误分层暴露给 v2 (见 internal/gateway/v2.ErrorWriter)。
//
// ⚠️ 用包级变量而不是参数传递, 是因为 NewBFFHandler 与 NewV2Handler 由
// cmd/gateway/main.go 分别构造, 而错误处理器诞生在前者内部。
// ⛔ 若将来 v1 下线, 这段要跟着搬到独立的 errors 包, 而不是留一个悬空的全局。
type errWriters struct {
	resp func(http.ResponseWriter, *http.Request, error)
	bind func(http.ResponseWriter, *http.Request, error)
}

func (e *errWriters) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e.resp(w, r, err)
}

func (e *errWriters) WriteBindError(w http.ResponseWriter, r *http.Request, err error) {
	e.bind(w, r, err)
}

// sharedErrs 在 NewBFFHandler 里被赋值。
var sharedErrs *errWriters

// ErrorWriters 返回 v1 的错误处理器供 v2 使用。
// ⚠️ 必须在 NewBFFHandler 之后调用, 否则返回 nil —— cmd/gateway/main.go
// 的构造顺序保证了这一点 (v1 在前)。
func ErrorWriters() *errWriters { return sharedErrs }
