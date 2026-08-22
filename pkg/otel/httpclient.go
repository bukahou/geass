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
// timeout 保持调用方原有语义 (当前各 client 均为 10s)。
func NewHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: otelhttp.NewTransport(http.DefaultTransport),
	}
}
