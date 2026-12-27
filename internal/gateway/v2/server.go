// Package v2 装配 API v2 的 BFF handler。
//
// # ⭐ 与不带版本号的那一份 (internal/gateway, 登录) 的关系: 并行, 不相干
//
//	mux.Handle("/api/",    corsMW(restAuthMW.Handler(bff)))
//	mux.Handle("/api/v2/", corsMW(restAuthMW.Handler(bffV2)))
//
// Go 1.22+ 的 ServeMux 按【最长前缀】匹配, 所以 /api/v2/... 天然落到 v2,
// 其余落到那一份 —— ⛔ 不需要在任何地方写"这个路径归谁"的判断。
//
// ⭐ 两者共用【同一个】restAuthMW 实例: 验签、权限查询、成人门禁、
// 伪造身份头剥离全部同一套。v2 不新增任何认证逻辑 (那些在共享模块
// gokit/localauth 与 user 服务里), 只是复用注入结果。
package v2

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/bukahou/geass/gen/admin/v1/adminv1connect"
	favoritev1connect "github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	historyv1connect "github.com/bukahou/geass/gen/history/v1/historyv1connect"
	libraryv1connect "github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/devicecookie"
	"github.com/bukahou/geass/internal/gateway/keywordguard"
	gatewayshared "github.com/bukahou/geass/internal/gateway/shared"
	"github.com/bukahou/geass/internal/gateway/v2/admin"
	"github.com/bukahou/geass/internal/gateway/v2/browse"
	"github.com/bukahou/geass/internal/gateway/v2/detail"
	"github.com/bukahou/geass/internal/gateway/v2/diary"
	"github.com/bukahou/geass/internal/gateway/v2/library"
	"github.com/bukahou/geass/internal/gateway/v2/me"
	"github.com/bukahou/geass/internal/gateway/v2/profile"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"github.com/bukahou/geass/pkg/clientsource"
)

// bffServer 组合各 feature handler 成完整的 v2 StrictServerInterface。
//
// 与 internal/gateway 同一个模式: 各 feature 的 Handler 实现各自那组方法, 嵌入即补齐。
// 第二批起 me / library 的 handler 也嵌进来。
type bffServer struct {
	*browse.Handler
	*meHandler
	*detailHandler
	*diaryHandler
	*libraryHandler
	*profileHandler
	*adminHandler
}

// meHandler 是 me.Handler 的类型别名。
//
// ⚠️ 两个包的 handler 都叫 Handler, 直接嵌入会撞字段名 (都叫 Handler),
// 编译不过。别名让嵌入后的字段名变成 meHandler, 方法照常提升 ——
// ⛔ 不要为此把某个包的 Handler 改名: 各包内部叫 Handler 是本仓一贯的形状,
// 为了装配处的一个字段名去改包的公开类型名, 是让尾巴摇狗。
type meHandler = me.Handler

// detailHandler 同理 —— 见上一行的理由。
type detailHandler = detail.Handler

// diaryHandler 同理。
type diaryHandler = diary.Handler

// libraryHandler 同理 (追番与片单)。
type libraryHandler = library.Handler

// profileHandler 同理 (账号: 我是谁, 账号与安全)。
type profileHandler = profile.Handler

type adminHandler = admin.Handler

// ErrorWriter 由 gateway 包注入 —— v2 复用它的错误分层与 traceId,
// ⛔ 不另写一套 (两套错误格式会让客户端要写两份处理)。
type ErrorWriter interface {
	WriteError(w http.ResponseWriter, r *http.Request, err error)
	WriteBindError(w http.ResponseWriter, r *http.Request, err error)
}

// NewHandler 构造 v2 BFF handler。
//
// 返回按完整路径模板注册了全部 v2 路由的 ServeMux —— 上层还拿它查请求落在哪条模板上,
// 用于给服务端 span 命名 (见 pkg/server.RecordRoute)。
func NewHandler(
	media *client.MediaClients,
	history historyv1connect.HistoryServiceClient,
	favorite favoritev1connect.FavoriteServiceClient,
	libClient libraryv1connect.LibraryServiceClient,
	user userv1connect.UserServiceClient,
	adminClient adminv1connect.AdminServiceClient,
	perms shared.PermissionSource,
	ew ErrorWriter,
	guard *keywordguard.Guard,
	logger *slog.Logger,
) *http.ServeMux {
	if logger == nil {
		logger = slog.Default()
	}
	srv := &bffServer{
		Handler:        browse.NewHandler(media, libClient, history, favorite),
		meHandler:      me.NewHandler(history, favorite, media),
		detailHandler:  detail.NewHandler(media, history, favorite, libClient),
		diaryHandler:   diary.NewHandler(history),
		libraryHandler: library.NewHandler(libClient, media),
		profileHandler: profile.NewHandler(user),
		adminHandler:   admin.NewHandler(user, adminClient),
	}

	strictSI := api.NewStrictHandlerWithOptions(
		srv,
		[]api.StrictMiddlewareFunc{forwardMetadata(perms), guardKeyword(guard)},
		api.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  ew.WriteBindError,
			ResponseErrorHandlerFunc: ew.WriteError,
		},
	)
	mux := http.NewServeMux()
	api.HandlerWithOptions(strictSI, api.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: ew.WriteBindError,
		// 解码请求体之前: 组合筛选的请求带了已拿掉的字段 → 400 (生成代码会静默忽略它)
		Middlewares: []api.MiddlewareFunc{browse.RejectRemovedQueryFields(ew.WriteError)},
	})
	return mux
}

// forwardMetadata 把网关验签注入的 header 存进 ctx。
//
// 除了透传给下游的 metadata, 还把【权限集】解析进 ctx ——
// v2 的 /browse/library 与 /search 要按权限过滤 sections / groups,
// 那是在网关层做的判断 (下游不知道调用者是谁)。
func forwardMetadata(perms shared.PermissionSource) api.StrictMiddlewareFunc {
	return func(f api.StrictHandlerFunc, _ string) api.StrictHandlerFunc {
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			ctx = client.WithForwardedMetadata(ctx, r.Header)
			ctx = shared.WithPermissions(ctx, r.Header, perms)
			// 来源地址、设备与语言: 改密、近期认证这几个接口要转交给下游。⛔ 认不出来源时这里不记日志 ——
			// 每个浏览请求都经过; 用得着它的接口由限频率 (authlimit) 与下游各自留痕
			address, _ := clientsource.Lookup(r)
			ctx = gatewayshared.WithClientHeaders(clientsource.WithAddress(ctx, address), r)
			ctx = devicecookie.Attach(ctx, w, r)
			return f(ctx, w, r, request)
		}
	}
}

// guardKeyword 是 strict 中间件: 带关键词的请求先过 keywordguard, 被拒的不走到处理函数。
func guardKeyword(guard *keywordguard.Guard) api.StrictMiddlewareFunc {
	return func(f api.StrictHandlerFunc, _ string) api.StrictHandlerFunc {
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			if err := guard.Check(ctx, w, r, request); err != nil {
				return nil, err
			}
			return f(ctx, w, r, request)
		}
	}
}
