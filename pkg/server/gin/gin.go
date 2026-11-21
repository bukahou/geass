// Package gin 是 types.Server 接口的 Gin 实现。
//
// Gin 是中国 Go 圈最流行的 HTTP 框架, 性能宣称高 (用 radix tree 路由)。
// 但 API 风格跟标准库不一致 (gin.Context vs http.Request/Writer), 跟 Connect 配合时
// 需要 gin.WrapH 桥接, 框架红利打折扣。
//
// 训练目的: 对比 Gin 跟标准库的 API 差异; 实用上不推荐用于 Connect 服务。
package gin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	framework "github.com/gin-gonic/gin"

	"github.com/bukahou/geass/pkg/server"
	"github.com/bukahou/geass/pkg/server/types"
)

// Kind 是本实现的 registry 标识符。
const Kind types.Kind = "gin"

// init 自注册到 pkg/server.Registry。
func init() {
	server.Register(Kind, New)
}

// New 构造 Gin 实现的 types.Server。
func New() types.Server { return &impl{} }

type impl struct{}

// Run 用 Gin engine 包装外部 handler, 启动 http.Server + h2c。
func (impl) Run(ctx context.Context, cfg types.Config, handler http.Handler) error {
	cfg = types.WithDefaults(cfg)

	// Gin 默认 mode 是 debug, 生产场景应该 ReleaseMode (不打 ANSI 色彩日志)
	framework.SetMode(framework.ReleaseMode)
	g := framework.New()

	// Gin 的 NoRoute 把"没匹配的路径"作为 catch-all 转给外部 handler。
	// 因为我们不在 Gin 里注册任何具体路由 (Connect 自己处理), 所有请求都走 NoRoute。
	g.NoRoute(framework.WrapH(handler))

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           g, // gin.Engine 实现了 http.Handler
		Protocols:         protocols,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("服务监听中 (gin)", "addr", cfg.Addr)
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
