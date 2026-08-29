package otel

import (
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// NewHTTPClient 构造带出站追踪的 HTTP client, 用于所有服务间 Connect 调用。
//
// 它做的唯一一件事: 把 Transport 换成 otelhttp 包装版, 于是每个出站请求
// 自动带上 traceparent header, 并产生一个 CLIENT span。
//
// 这是跨进程链路的【执行侧】—— Init() 里设置的 propagator 是前提 (定义"怎么
// 编码 trace context"), 这里才是真正把 header 写进请求的动作。两者缺一,
// 下游服务就提取不到父 span, 链路在这一跳断开。
//
// 与全局 TracerProvider 的关系: otelhttp 默认读取全局 provider。
// 因此 Init() 未调用 (或 endpoint 未配置) 时, 这里返回的 client 行为
// 与裸 http.Client 等价 —— 不产生 span、不注入 header、无额外开销。
// 调用方不需要判断"追踪是否启用", 无脑用即可。
//
// # 为什么不能直接用 http.DefaultTransport (2026-08-29 压测实测)
//
// 服务端早已开了 h2c (pkg/server/nethttp: protocols.SetUnencryptedHTTP2(true)),
// 但【客户端没配对应的 Protocols】—— Go 的自动 HTTP/2 只在 https 下生效,
// 明文 http:// 默认只跑 HTTP/1.1。于是协商不上, 服务间通信全部退回 1.1。
//
// ClickHouse 实测 (压测期间 20 分钟):
//
//	geass-gateway  946,700 条 span  network.protocol.version = 1.1
//	geass-media    499,696 条 span  同上
//	→ 一条 HTTP/2 都没有
//
// 后果不是报错, 是【连接 churn】: HTTP/1.1 一条连接同时只能跑一个请求,
// 而 DefaultTransport 的 MaxIdleConnsPerHost 默认仅 2 —— 请求结束后只留 2 条复用,
// 其余直接关闭, 下一个请求要重新 TCP 握手。gateway 是扇出方 (一个外部请求打多个下游),
// 这笔开销全压在它身上:
//
//	压测 1034 QPS 时  gateway 3907m/4000m (97%)  ← 打满
//	                  media   587m/4000m (15%)
//	                  favorite 166m/2000m (8%)
//	纯做路由/验签/扇出的 BFF, CPU 花得比真正查库的 media 多 6.6 倍 —— 比例不正常。
//
// HTTP/2 一条连接可多路复用数百并发请求, 连接数需求下降一个数量级。
//
// timeout 保持调用方原有语义 (当前各 client 均为 5s/10s)。
func NewHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: otelhttp.NewTransport(newH2CTransport()),
	}
}

// newH2CTransport 单独抽出, 是为了让测试能【直接】验证协议与连接池配置 ——
// 否则它被 otelhttp 包装后拿不到, 测试只能 skip, 而 skip 的测试等于没测。
func newH2CTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()

	// ⭐ 与服务端对称: 明文 HTTP/2 (h2c)。用标准库 Protocols 而非已弃用的
	// golang.org/x/net/http2 —— 与 pkg/server/nethttp 保持一致。
	//
	// ⚠️ 必须【只留 UnencryptedHTTP2、不含 HTTP1】。标准库文档原文:
	//   "If Protocols includes UnencryptedHTTP2 and does not include HTTP1,
	//    the transport will use unencrypted HTTP/2 for requests for http:// URLs."
	// 两个都开的话, 明文请求仍走 HTTP/1.1 —— 因为客户端无法预先探测服务端支不支持
	// h2c, 标准库刻意不做自动升级。所以【h2c 与自动回落不可兼得】, 必须取舍。
	//
	// 这里选 h2c-only, 因为本 client 只用于【集群内服务间调用】, 而全部 6 个服务
	// 都由同一份 pkg/server/nethttp 启动、都开了 SetUnencryptedHTTP2 ——
	// 没有"某个下游不支持"的情形。若将来要调集群外的 HTTP/1.1 服务, 那应该用
	// 另一个 client 而不是放宽这里。
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	tr.Protocols = protocols

	// 连接池: HTTP/2 下单连接可多路复用, 池大小影响变小, 但仍显式设置 ——
	// 默认的 MaxIdleConnsPerHost=2 是为 HTTP/1.1 时代定的, 不该继承。
	tr.MaxIdleConnsPerHost = 100
	tr.MaxIdleConns = 200

	return tr
}
