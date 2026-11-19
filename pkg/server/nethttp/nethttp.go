// Package nethttp 是 types.Server 接口的标准库 net/http 实现。
//
// 这是 pkg/server 的**默认实现**, 被 Facade 入口 (server.Run) 内部使用。
// 调用方一般不需要直接 import 本子包 — Facade 会自动用。
//
// 想显式用 (跟其他实现平级): import nethttpsrv "github.com/.../pkg/server/nethttp"
//
// 适合: media / auth / user / history / favorite 等纯 Connect 服务。
package nethttp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/bukahou/geass/pkg/server"
	"github.com/bukahou/geass/pkg/server/types"
)

// Kind 是本实现的 registry 标识符。
const Kind types.Kind = "nethttp"

// init 自注册到 pkg/server.Registry, 让 server.Run(WithKind("nethttp")) 能找到本实现。
// 调用方只需 _ import 本包即可触发注册。
func init() {
	server.Register(Kind, New)
}

// New 构造 net/http 实现的 types.Server。
func New() types.Server { return &impl{} }

type impl struct{}

// Run 启动 net/http server + h2c, 监听信号优雅关停。
func (impl) Run(ctx context.Context, cfg types.Config, handler http.Handler) error {
	cfg = types.WithDefaults(cfg)

	// h2c: HTTP/2 cleartext, Go 1.24+ 标准库原生支持。
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		Protocols:         protocols,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("服务监听中 (net/http)", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	slog.Info("服务已停止")
	return nil
}
