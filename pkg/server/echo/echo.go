// Package echo 是 types.Server 接口的 Echo v4 实现。
//
// 用 Echo 框架启动 HTTP server, 把外部 http.Handler 接到 Echo 的 catch-all 路由上。
// 训练 / 对比目的: 看 Echo 跟标准库的差异; 实用场景: gateway 可能受益于 Echo 的中间件生态。
//
// 注意: 当前 Connect-RPC 场景下 Echo 的中间件红利体现不出来 (因为 Connect handler 是黑盒),
// Echo 在这里相当于"门面 + h2c server"。
package echo

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	framework "github.com/labstack/echo/v4"

	"github.com/bukahou/geass/pkg/server"
	"github.com/bukahou/geass/pkg/server/types"
)

// Kind 是本实现的 registry 标识符。
const Kind types.Kind = "echo"

// init 自注册到 pkg/server.Registry, 让 server.Run(WithKind("echo")) 能找到本实现。
// 调用方 _ import 本包即可触发注册。
func init() {
	server.Register(Kind, New)
}

// New 构造 Echo v4 实现的 types.Server。
func New() types.Server { return &impl{} }

type impl struct{}

// Run 启动 Echo server (底层仍是 net/http + h2c), 信号驱动优雅关停。
func (impl) Run(ctx context.Context, cfg types.Config, handler http.Handler) error {
	cfg = types.WithDefaults(cfg)

	e := framework.New()
	e.HideBanner = true // 不打印 Echo banner (生产 JSON 日志环境不要 ASCII art)
	e.HidePort = true

	// 把外部 handler 作为 catch-all 挂上 (Connect 自己处理所有 RPC 路径)
	// Echo 的 e.Any("/*") 会拦截所有方法 + 所有路径。
	e.Any("/*", framework.WrapHandler(handler))

	// h2c: HTTP/2 cleartext。Echo 内部用 net/http, 我们用 Server() 拿底层 *http.Server 配置。
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	e.Server.Protocols = protocols
	e.Server.ReadHeaderTimeout = cfg.ReadHeaderTimeout
	e.Server.ReadTimeout = cfg.ReadTimeout
	e.Server.IdleTimeout = cfg.IdleTimeout

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("服务监听中 (echo)", "addr", cfg.Addr)
		if err := e.Start(cfg.Addr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-ctx.Done():
		slog.Info("上下文取消, 开始关停")
	case sig := <-sigCh:
		slog.Info("收到关停信号", "signal", sig.String())
	case err := <-serverErr:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := e.Shutdown(shutdownCtx); err != nil {
		return err
	}
	slog.Info("服务已停止")
	return nil
}
