package server

import (
	"context"
	"net/http"
	"strings"

	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
)

// 服务端 span 按路由模板命名 —— 给对外路径带编号的服务 (网关) 用, 由 Run 的 WithRouteNames 打开。
//
// 按 OpenTelemetry HTTP 语义约定: span 名 = 「方法 + 路由模板」(GET /api/v2/browse/movie/{id}/related),
// 并设 http.route; 具体路径仍在 url.path。没匹配到路由的请求 span 名只用方法。
// 否则同一个接口会按编号拆成成百上千个 span 名, 错误也随之拆散。
//
// ⚠️ 内部服务 (Connect) 不打开: 它们的路径本身是 /包.服务/方法、不带编号, 而挂在 mux 上的模式只是
// 服务前缀 (/media.voice.v1.VoiceService/), 拿模式命名会丢掉方法名。

// routeSlot 一次请求的路由模板。指针放进 ctx: 请求在中间件里被复制后, 各层看到的仍是同一个槽。
type routeSlot struct{ route string }

type routeSlotKey struct{}

func routeSlotFrom(ctx context.Context) (*routeSlot, bool) {
	slot, ok := ctx.Value(routeSlotKey{}).(*routeSlot)
	return slot, ok
}

// RouteLookup 能回答「这个请求会落到哪条路由模板」的路由器。*http.ServeMux 满足。
type RouteLookup interface {
	Handler(r *http.Request) (h http.Handler, pattern string)
}

// RecordRoute 返回中间件: 进入时向 router 查出本请求的路由模板, 记作服务端 span 的名字与 http.route。
//
// router 要传【最内层】那个按完整路径注册模板的路由器 (如 oapi-codegen 生成的 ServeMux)。
// ⭐ 进入时就查, 而不是等 router 分发完再读 r.Pattern: 鉴权 / CORS 等中间件可能在到达 router 之前
// 就回了 401 / 403, 这些请求同样要归到对应接口。
// 未经 Run(…, WithRouteNames()) 启动时 (ctx 里没有槽) 什么也不做。
func RecordRoute(router RouteLookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if slot, ok := routeSlotFrom(r.Context()); ok {
				if _, pattern := router.Handler(r); pattern != "" {
					slot.route = routeOfPattern(pattern)
					// span 是 withTracing 里 otelhttp 开的那个服务端 span (本中间件跑在它内层, 且先于任何下游调用)
					span := trace.SpanFromContext(r.Context())
					span.SetName(spanNameByRoute(r.Method, slot.route))
					span.SetAttributes(semconv.HTTPRoute(slot.route))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// withRouteSlot 给请求放一个空槽, 供 RecordRoute 填、span 名生成器读。放在 otelhttp 外层,
// 这样 otelhttp 开 span 时与它分发后重算名字时 (见 WithSpanNameFormatter 的说明) 读到的都是同一个槽。
func withRouteSlot(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), routeSlotKey{}, &routeSlot{})))
	})
}

// routeOfPattern 从 ServeMux 模式 ("GET /api/v2/x/{id}"、"host/path") 取出路径模板部分。
func routeOfPattern(pattern string) string {
	if i := strings.IndexByte(pattern, '/'); i >= 0 {
		return pattern[i:]
	}
	return ""
}

// knownMethods 语义约定里的标准方法; 其余方法在 span 名里记作 "HTTP", 避免任意方法名撑大基数。
var knownMethods = map[string]bool{
	http.MethodGet: true, http.MethodHead: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodConnect: true,
	http.MethodOptions: true, http.MethodTrace: true,
}

// spanNameByRoute 「方法 + 路由模板」; 没有模板时只用方法。
func spanNameByRoute(method, route string) string {
	m := strings.ToUpper(method)
	if !knownMethods[m] {
		m = "HTTP"
	}
	if route == "" {
		return m
	}
	return m + " " + route
}
