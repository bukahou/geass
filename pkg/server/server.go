// Package server 是 HTTP server 启停的 Facade 入口 (单一对外 API)。
//
// 跟 Go 标准库 database/sql 一样, 采用 Facade + Registry (driver 模式):
//
//	调用方:
//	  import (
//	      "github.com/bukahou/geass/pkg/server"
//	      _ "github.com/bukahou/geass/pkg/server/nethttp"   // 必需: 注册默认实现
//	      _ "github.com/bukahou/geass/pkg/server/echo"      // 可选: 想用 echo 加这行
//	  )
//
//	  // 用默认实现 (nethttp):
//	  server.Run(ctx, server.Config{Addr: ":9002"}, mux)
//
//	  // env 字符串选实现 (跟 sql.Open("mysql", dsn) 一致):
//	  server.Run(ctx, cfg, mux, server.WithKind("echo"))
//
//	  // 直接传具体实现 (绕过 Registry):
//	  server.Run(ctx, cfg, mux, server.WithImpl(echosrv.New()))
//
// 设计哲学 (Facade + Registry + Interface 三层):
//   - 顶层 Facade (Run): 单一入口
//   - 中层 Registry (Register/New/WithKind): driver 注册表, 跟 database/sql 一致
//   - 底层 Interface (types.Server): 强制实现签名一致
//
// pkg/server 包**不 import 任何实现子包**, 各实现通过 init() 自注册。
// 这跟 database/sql 完全一致, 是 Go 圈的"driver 模式"标准做法。
package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/bukahou/geass/pkg/server/types"
)

// healthPath 是各服务的健康检查路径。
const healthPath = "/health"

// shouldObserve 判定一个请求是否值得观测 (产生 span 与访问日志)。
//
// 追踪与访问日志【共用同一判断】—— 两处各写一份必然漂移, 结果是某类流量
// 在 trace 里被过滤了却仍在日志里刷屏 (或反之)。
//
// 排除的两类都是无诊断价值的高频噪声:
//
//	/health  —— kubelet 秒级探针
//	OPTIONS  —— CORS 预检, 曾占 trace 列表近一半
//
// 在【源头】不产生优于在 Collector 侧过滤: 省网络、省存储, 且让本仓库的
// 观测行为自洽, 不依赖另一个仓库的配置才能正确工作。
func shouldObserve(r *http.Request) bool {
	return r.URL.Path != healthPath && r.Method != http.MethodOptions
}

// withTracing 给 handler 套上 OTel HTTP instrumentation。
//
// 这是【服务端埋点的唯一注入点】: 因为 6 个服务的入站流量全部经由 Run(),
// 而 Run() 又是 4 个 driver (nethttp/gin/echo/chi) 的共同入口, 所以这一处
// 包装即覆盖"所有服务 × 所有 driver", 且以后新增服务自动获得追踪。
//
// 未初始化 TracerProvider 时 (pkg/otel.Init 未调用或未配 endpoint),
// otelhttp 读到的是全局 no-op provider, 此处等价于透明转发。
//
// routeNames 为 true 时 span 按路由模板命名 (网关), 见 route.go。
func withTracing(handler http.Handler, routeNames bool) http.Handler {
	traced := otelhttp.NewHandler(handler, "",
		// span name 必须由 formatter 生成 —— otelhttp 的第二个参数是固定字符串,
		// 直接用会导致【所有 span 同名】, 在 APM 里完全无法区分接口。
		otelhttp.WithSpanNameFormatter(spanName),
		// 与访问日志共用同一判断, 见 shouldObserve
		otelhttp.WithFilter(shouldObserve),
	)
	if !routeNames {
		return traced
	}
	return withRouteSlot(traced)
}

// spanName 生成服务端 span 名。
//
//   - 按路由模板命名时 (ctx 里有槽, 见 route.go): 方法 + 模板; 还没 / 没有匹配到路由时只用方法。
//   - 其余 (内部 Connect 服务): 方法 + 路径。Connect 的 URL 路径天然是
//     /geass.media.anime.v1.AnimeService/GetByID, 本身就带完整的服务与方法语义、不带编号,
//     无需额外的 RPC instrumentation 就已可读。
//
// ⚠️ otelhttp 在分发后若发现请求带了 Pattern 会再调一次本函数重算名字, 所以两种情况都⛔不能读 r.Pattern:
// 内部服务的 mux 模式只是服务前缀, 网关外层 mux 的模式只是 /api/v2/。
func spanName(_ string, r *http.Request) string {
	if slot, ok := routeSlotFrom(r.Context()); ok {
		return spanNameByRoute(r.Method, slot.route)
	}
	return r.Method + " " + r.URL.Path
}

// Server 是 types.Server 的别名 (调用方用 server.Server 即可)。
type Server = types.Server

// Config 是 types.Config 的别名。
type Config = types.Config

// Kind 是 types.Kind 的别名 (server 实现的字符串标识)。
type Kind = types.Kind

// DefaultKind 是 server.Run() 不传 WithKind 时使用的默认实现。
// 前提: 调用方必须 _ import 对应实现子包让它注册到 registry。
const DefaultKind Kind = "nethttp"

// ============ Registry (driver 注册表) ============

var (
	registryMu sync.RWMutex
	registry   = map[Kind]func() Server{}
)

// Register 让实现包通过 init() 把自己注册到 registry。
//
// 重复注册 / 注册 nil 会 panic (开发期 fail fast)。
// 跟 database/sql.Register 模式完全一致。
//
// 实现包用法:
//
//	package echo
//	func init() {
//	    server.Register("echo", New)
//	}
func Register(kind Kind, factory func() Server) {
	registryMu.Lock()
	defer registryMu.Unlock()
	if factory == nil {
		panic("server: Register factory is nil")
	}
	if _, dup := registry[kind]; dup {
		panic("server: Register 已存在 kind " + string(kind))
	}
	registry[kind] = factory
}

// New 根据 kind 字符串从 registry 构造对应的 Server 实现。
// 没注册返回 error (提示用户漏了 _ import)。
func New(kind Kind) (Server, error) {
	registryMu.RLock()
	factory, ok := registry[kind]
	registryMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("server: 实现 %q 未注册 (是否漏了 _ import 对应实现子包?)", kind)
	}
	return factory(), nil
}

// Kinds 返回当前已注册的所有 kind, 用于调试 / 列表。
func Kinds() []Kind {
	registryMu.RLock()
	defer registryMu.RUnlock()
	kinds := make([]Kind, 0, len(registry))
	for k := range registry {
		kinds = append(kinds, k)
	}
	return kinds
}

// ============ Facade ============

// Run 是 pkg/server 的 Facade 入口 (单一对外 API)。
//
// 工作流:
//  1. 用 DefaultKind ("nethttp") 从 registry 找默认实现 (前提: 已 _ import nethttp)
//  2. 遍历 opts 应用 Option (可被 WithKind / WithImpl 覆盖)
//  3. 若最终 server 为 nil (调用方既没 _ import 默认实现, 也没传 WithImpl) 返回错误
//  4. 调用 server.Run 启动
func Run(ctx context.Context, cfg Config, handler http.Handler, opts ...Option) error {
	var chosen runOptions

	// 尝试用默认 kind (即使失败也不要紧, 调用方可能用 WithImpl 覆盖)
	if impl, err := New(DefaultKind); err == nil {
		chosen.srv = impl
	}

	// Option 链应用
	for _, opt := range opts {
		opt(&chosen)
	}

	// 配了没注册的实现: 拒绝启动, ⛔ 不悄悄退回默认实现 —— 否则启动日志写着 echo, 实际跑的是 net/http
	if chosen.err != nil {
		return chosen.err
	}
	srv := chosen.srv
	if srv == nil {
		return fmt.Errorf("server: 未找到可用实现 (检查 _ import 实现子包, 已注册: %v)", Kinds())
	}

	// 观测包装放在最外层 —— 保证覆盖 handler 树上的所有路由, 且先于任何
	// 业务中间件执行, 这样 span 与访问日志的耗时都包含完整的请求处理时间。
	//
	// ⚠️ 顺序不可颠倒: withTracing 必须在【外层】。
	//
	// otelhttp 是把带 span 的【新 request】传给内层 handler, 而不是修改原来那个
	// (http.Request 不可变)。所以只有跑在它内层的中间件才拿得到 span ——
	// 若写成 withAccessLog(withTracing(h)), 访问日志位于外层, 读到的是尚未
	// 注入 span 的旧 ctx, TraceId 恒为空。
	// 这个错误上线过一次: 日志正常上报但 ClickHouse 里 with_trace 全是 0。
	// 健康检查在最外层 (见 withHealth): 探针请求不进追踪与访问日志。
	// panic 兜底在最内层 (见 withRecover): 拿得到服务端 span, 访问日志也照常记下这次 5xx。
	return srv.Run(ctx, cfg, buildHandlerChain(handler, chosen.routeNames))
}

// buildHandlerChain 是 Run 交给 server 实现的 handler, 由外到内: 健康检查 → 追踪 → 访问日志 → panic 兜底 → handler。
// 顺序的理由见 Run; 测试经这里拿到与生产相同的组合。
func buildHandlerChain(handler http.Handler, routeNames bool) http.Handler {
	return withHealth(withTracing(withAccessLog(withRecover(handler)), routeNames))
}

// Option 是 Facade 的扩展点 (Option Pattern, Go 经典写法)。
type Option func(*runOptions)

// runOptions 是 Option 链的累积结果: 选中的实现, 选择过程中的错误, 以及 span 是否按路由模板命名。
type runOptions struct {
	srv        Server
	err        error
	routeNames bool
}

// WithRouteNames 让服务端 span 按路由模板命名 (方法 + 模板, 并设 http.route)。
// 只对在路由前挂了 RecordRoute 的请求生效; 其余请求 (没匹配到路由) 的 span 名只用方法。见 route.go。
func WithRouteNames() Option {
	return func(target *runOptions) { target.routeNames = true }
}

// WithKind 通过 kind 字符串从 Registry 选实现 (跟 database/sql.Open 一致)。
//
// 例:
//
//	import _ "github.com/.../pkg/server/echo"   // 触发 init 注册
//	server.Run(ctx, cfg, mux, server.WithKind("echo"))
//
// kind 为空表示用默认实现; kind 未注册时 Run 返回错误、不启动。
func WithKind(kind Kind) Option {
	return func(target *runOptions) {
		if kind == "" {
			return
		}
		impl, err := New(kind)
		if err != nil {
			target.err = err
			return
		}
		target.srv = impl
	}
}

// WithImpl 直接传具体 Server 实现 (绕过 Registry)。
//
// 适合"不想用 _ import 但想显式选实现"的场景:
//
//	import echosrv "github.com/.../pkg/server/echo"
//	server.Run(ctx, cfg, mux, server.WithImpl(echosrv.New()))
func WithImpl(impl Server) Option {
	return func(target *runOptions) { target.srv = impl }
}
