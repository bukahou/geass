// Package types 定义 server 包的类型契约 (Server interface + Config)。
//
// 独立子包的设计动机:
//
//	pkg/server          (Facade) ──→  pkg/server/nethttp  (默认实现) ──┐
//	                    ──→  pkg/server/types  ───────────────────────┤
//	pkg/server/echo / chi / gin (其他实现) ──→  pkg/server/types  ────┘
//
// 所有实现 import types 子包拿 Server interface, 顶层 server 包通过 type alias
// 把这些类型转出, 调用方仍然只看 server.Server / server.Config (Facade 透明)。
//
// 不直接放在顶层 server 包: 那样会导致"顶层 server 包 import nethttp 子包,
// nethttp 子包 import 顶层 server 包" 循环依赖。
package types

import (
	"context"
	"net/http"
	"time"
)

// Kind 是 server 实现的标识符 (字符串), 由各实现自己定义并通过 init() 注册到 pkg/server.Register。
//
// 例: "nethttp" / "echo" / "chi" / "gin"。
//
// 用法 (跟 database/sql.Open 的 driver name 风格一致):
//
//	import _ "github.com/.../pkg/server/echo"   // _ import 触发 init 注册
//	server.Run(ctx, cfg, mux, server.WithKind("echo"))
type Kind string

// Server 是 HTTP server 启停的统一抽象。
//
// 实现负责:
//   - 监听 cfg.Addr 端口 (含 h2c 支持以兜住 Connect-RPC 多协议)
//   - 把外部 handler (mux / Echo / chi / gin 实例都可以) 接入自己的路由器
//   - 监听 SIGINT/SIGTERM 信号, 优雅关停
//
// Run 阻塞直到 ctx 取消 / 信号到达 / 启动失败。
type Server interface {
	Run(ctx context.Context, cfg Config, handler http.Handler) error
}

// Config 是所有实现共享的 server 启停参数。
type Config struct {
	// Addr 是监听地址, 含 ":" 前缀 (如 ":9002")。必填。
	Addr string

	// ShutdownTimeout 是优雅关停超时, 默认 10s。
	ShutdownTimeout time.Duration

	// ReadHeaderTimeout 是 HTTP header 读取超时, 默认 10s。
	// 防 slowloris 攻击 (client 故意慢慢发 header 占用连接)。
	ReadHeaderTimeout time.Duration

	// ReadTimeout 是读完整个请求 (含 body) 的超时, 默认 30s。只限 header 的话, 慢慢发 body 照样能占住连接。
	ReadTimeout time.Duration

	// IdleTimeout 是 keep-alive 连接的空闲上限, 默认 120s。不设时退回 ReadTimeout;
	// 设了也让服务间的长连接定期重建, 新连接才会按负载均衡分到新副本上。
	IdleTimeout time.Duration
}

// WithDefaults 把缺省的 Config 字段填充为默认值。各实现内部用。
func WithDefaults(c Config) Config {
	if c.ShutdownTimeout == 0 {
		c.ShutdownTimeout = 10 * time.Second
	}
	if c.ReadHeaderTimeout == 0 {
		c.ReadHeaderTimeout = 10 * time.Second
	}
	if c.ReadTimeout == 0 {
		c.ReadTimeout = 30 * time.Second
	}
	if c.IdleTimeout == 0 {
		c.IdleTimeout = 120 * time.Second
	}
	return c
}
