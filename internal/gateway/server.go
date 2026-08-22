// server.go 装配 gateway 的 BFF (对外 REST) handler。
//
// 跟 router.go 的关系 (新旧并存):
//   - server.go (本文件): /api/* → Connect client 调下游 → mapper 转 DTO (BFF, 新)
//   - router.go: 其余 Connect path → httputil.ReverseProxy 透传 (旧, 逐步退役)
//
// 装配机制 (Go struct embedding):
//
//	生成的 StrictServerInterface 当前只有 anime 7 个方法, bffServer 嵌入 *anime.Handler 即满足。
//	未来加 drama/av..., 各自一个 feature 包 + 嵌入一个 Handler, 自动补齐对应方法 (方法名不冲突)。
//
// 错误映射 (两层钩子统一成 Error{code,message} JSON):
//   - 参数绑定失败 (如 id 非数字)       → 400 invalid_argument
//   - handler 返回的下游 connect error  → 按 connect.Code 映射 HTTP status (中文 message 透传)
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"

	"github.com/bukahou/geass-v3/gen/favorite/v1/favoritev1connect"
	"github.com/bukahou/geass-v3/gen/history/v1/historyv1connect"
	gatewayapi "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/account"
	"github.com/bukahou/geass-v3/internal/gateway/admin"
	"github.com/bukahou/geass-v3/internal/gateway/album"
	"github.com/bukahou/geass-v3/internal/gateway/anime"
	"github.com/bukahou/geass-v3/internal/gateway/av"
	"github.com/bukahou/geass-v3/internal/gateway/client"
	"github.com/bukahou/geass-v3/internal/gateway/clip"
	"github.com/bukahou/geass-v3/internal/gateway/drama"
	"github.com/bukahou/geass-v3/internal/gateway/favorite"
	"github.com/bukahou/geass-v3/internal/gateway/history"
	"github.com/bukahou/geass-v3/internal/gateway/movie"
	"github.com/bukahou/geass-v3/internal/gateway/tag"
	"github.com/bukahou/geass-v3/internal/gateway/threed"
	"github.com/bukahou/geass-v3/internal/gateway/uraanime"
)

// 各 feature 的 handler 类型都叫 Handler, 直接嵌入会因字段同名冲突。
// 用类型别名给每个起不同的嵌入字段名 (别名嵌入时字段名取别名, 方法集照常提升)。
type (
	animeAPI    = anime.Handler
	dramaAPI    = drama.Handler
	tagAPI      = tag.Handler
	albumAPI    = album.Handler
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
	*albumAPI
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
func NewBFFHandler(media *client.MediaClients, user *client.UserClients, fav favoritev1connect.FavoriteServiceClient, hist historyv1connect.HistoryServiceClient, oidc *account.OIDCHandler, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	srv := &bffServer{
		animeAPI:    anime.NewHandler(media, logger),
		dramaAPI:    drama.NewHandler(media, logger),
		tagAPI:      tag.NewHandler(media, logger),
		albumAPI:    album.NewHandler(media, logger),
		avAPI:       av.NewHandler(media, logger),
		uraanimeAPI: uraanime.NewHandler(media, logger),
		threedAPI:   threed.NewHandler(media, logger),
		clipAPI:     clip.NewHandler(media, logger),
		movieAPI:    movie.NewHandler(media, logger),
		accountAPI:  account.NewHandler(user, logger),
		adminAPI:    admin.NewHandler(user, logger),
		favoriteAPI: favorite.NewHandler(fav, logger),
		historyAPI:  history.NewHandler(hist, logger),
	}

	// handler 返回的错误 (主要是下游 connect error): 按 code 映射 HTTP status。
	respErr := func(w http.ResponseWriter, r *http.Request, err error) {
		status, code := mapConnectCode(connect.CodeOf(err))
		if status >= http.StatusInternalServerError {
			logger.ErrorContext(r.Context(), "BFF 下游调用失败", "path", r.URL.Path, "code", code, "err", err)
		}
		writeErrorJSON(w, status, code, errMessage(err))
	}
	// 参数绑定失败 (query/path 解析): 一律 400。
	bindErr := func(w http.ResponseWriter, r *http.Request, err error) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error())
	}

	strictSI := gatewayapi.NewStrictHandlerWithOptions(
		srv,
		[]gatewayapi.StrictMiddlewareFunc{forwardMetadata},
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

	return gatewayapi.HandlerWithOptions(strictSI, gatewayapi.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: bindErr,
	})
}

// forwardMetadata 是 strict 中间件: 把 gateway 验签注入的 X-User-Id 等 header
// 从 *http.Request 取出, 存进 ctx, 供 handler 经 client.NewMediaRequest 透传给下游。
//
// anime 全是公开浏览接口 (无 X-User-Id), 此处实际 no-op; 为后续 history/favorite 复制样板留通道。
func forwardMetadata(f gatewayapi.StrictHandlerFunc, _ string) gatewayapi.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		ctx = client.WithForwardedMetadata(ctx, r.Header)
		return f(ctx, w, r, request)
	}
}

// mapConnectCode 把下游 connect.Code 映射成 (HTTP status, 对外错误码字符串)。
func mapConnectCode(code connect.Code) (int, string) {
	switch code {
	case connect.CodeNotFound:
		return http.StatusNotFound, "not_found"
	case connect.CodeInvalidArgument:
		return http.StatusBadRequest, "invalid_argument"
	case connect.CodeUnauthenticated:
		return http.StatusUnauthorized, "unauthenticated"
	case connect.CodePermissionDenied:
		return http.StatusForbidden, "permission_denied"
	case connect.CodeAlreadyExists:
		return http.StatusConflict, "already_exists"
	case connect.CodeUnavailable:
		return http.StatusServiceUnavailable, "unavailable"
	case connect.CodeDeadlineExceeded:
		return http.StatusGatewayTimeout, "deadline_exceeded"
	default:
		return http.StatusInternalServerError, "internal"
	}
}

// errMessage 取 connect error 的中文 message (下游透传); 非 connect error 用原文。
func errMessage(err error) string {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

// writeErrorJSON 写统一错误响应 Error{code,message}。
func writeErrorJSON(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(gatewayapi.Error{Code: code, Message: message})
}
