// Package chi 是 types.Server 接口的 chi v5 实现。
//
// chi 设计哲学: "比标准 net/http 多一点, 比 Echo 少一点"。
// 路由器是 http.Handler, 不接管 server 启停, 所以这里仍然用标准 http.Server + h2c。
//
// 跟 net/http 的代码几乎一样, 只是把 Handler 换成 chi.Router。训练目的:
// 看 chi 怎么"几乎透明"地包装标准库。
package chi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	framework "github.com/go-chi/chi/v5"

	"github.com/bukahou/geass/pkg/server"
	"github.com/bukahou/geass/pkg/server/types"
)

// Kind 是本实现的 registry 标识符。
const Kind types.Kind = "chi"

// init 自注册到 pkg/server.Registry。
func init() {
	server.Register(Kind, New)
}

// New 构造 chi v5 实现的 types.Server。
func New() types.Server { return &impl{} }

type impl struct{}

// Run 用 chi.Router 包装外部 handler, 启动 http.Server + h2c。
func (impl) Run(ctx context.Context, cfg types.Config, handler http.Handler) error {
	cfg = types.WithDefaults(cfg)

	r := framework.NewRouter()
	// chi 的 Mount 把整个 handler 挂到 "/" 下, 接管所有路径。
	r.Mount("/", handler)

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r, // chi.Router 实现了 http.Handler
		Protocols:         protocols,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("服务监听中 (chi)", "addr", cfg.Addr)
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
