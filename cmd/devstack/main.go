// Command devstack 一键并行启动 7 个微服务 (auth/media/user/history/favorite/library/gateway),
// 统一日志聚合 + 优雅 cascading shutdown.
//
// 用途: 本地开发, 替代手动开 6 个终端跑 go run。
//
// 用法:
//
//	go run ./cmd/devstack
//
// 行为:
//   - 串行 go build 6 个 binary 到 bin/ (有缓存, 二次启动秒级)
//   - 并行启动 6 个 binary subprocess
//   - 每个子进程 stdout/stderr 加 [<name>] 彩色前缀转发到主进程 stdout
//   - 用 TCP dial 探测 6 个端口 ready, 全部 ready 后打印 banner
//   - 任一子进程崩溃 → 反向 SIGTERM 其余子进程 → 主进程退出
//   - Ctrl+C / SIGTERM → 反向 SIGTERM 全部子进程 → 5s 未退升级 SIGKILL → 主进程退出
//
// 设计: 完全不动 6 个 cmd/<svc>/main.go, devstack 只是外部编排器。
//
// 为何用 `go build` + binary 而非 `go run`:
//
//	go run 是中介进程, 不响应 SIGTERM (Go runtime 行为), 导致 shutdown 总要 5s SIGKILL.
//	直接执行 binary, 信号直达业务进程, graceful shutdown 在 ~100ms 完成.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// Service 是被编排的下游服务定义。
type Service struct {
	Name  string // "auth"
	Path  string // "./cmd/auth"  (源码相对路径, 用于 go build)
	Port  int    // 9000
	Color string // ANSI 色码 (日志前缀染色)
}

// ANSI 色码常量。
const (
	colorReset   = "\033[0m"
	colorBold    = "\033[1m"
	colorCyan    = "\033[36m"
	colorMagenta = "\033[35m"
	colorYellow  = "\033[33m"
	colorBlue    = "\033[34m"
	colorRed     = "\033[31m"
	colorGreen   = "\033[32m"
	colorGray    = "\033[90m"
)

// services 按 "自然启动顺序" 列出 (实际并行启动)。
// shutdown 时**反向遍历** (gateway → library → favorite → history → user → media → auth)。
var services = []Service{
	{Name: "auth", Path: "./cmd/auth", Port: 9000, Color: colorCyan},
	{Name: "media", Path: "./cmd/media", Port: 9002, Color: colorMagenta},
	{Name: "user", Path: "./cmd/user", Port: 9001, Color: colorYellow},
	{Name: "history", Path: "./cmd/history", Port: 9003, Color: colorBlue},
	{Name: "favorite", Path: "./cmd/favorite", Port: 9004, Color: colorRed},
	// ⚠️ 9007 —— 9005 是 gateway 的 gRPC 端口, 9006 曾给过已下线的 diary 服务。
	{Name: "library", Path: "./cmd/library", Port: 9007, Color: colorGray},
	{Name: "gateway", Path: "./cmd/gateway", Port: 8080, Color: colorGreen},
}

// binDir 是编译产物存放目录 (相对仓库根)。
const binDir = "bin"

// readyTimeout 是单个服务允许的最长 ready 时间。
const readyTimeout = 15 * time.Second

// shutdownGrace 是收到 SIGTERM 后给子进程的优雅退出时间, 超时升级 SIGKILL。
const shutdownGrace = 5 * time.Second

// running 是已启动的 subprocess 状态。
//
// exitedCh 用 close() 通知所有 receiver (crash 监听 + shutdown 等待),
// 多个 goroutine 都能 select <-exitedCh 而不互相抢读。
// exitErr 在 close 之前由 Wait() goroutine 写入, close 后由 receiver 安全读取。
type running struct {
	svc      Service
	cmd      *exec.Cmd
	exitedCh chan struct{} // close on subprocess exit
	exitErr  error         // 仅在 exitedCh close 后读取
}

// crashEvent 在某个子进程崩溃时通过 crashCh 发送给 main。
type crashEvent struct {
	proc *running
	err  error
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// ---- 编译 6 个 binary (利用 go build 缓存, 二次启动秒级) ----
	if err := buildAll(ctx); err != nil {
		devstackErr("编译失败: %v", err)
		os.Exit(1)
	}

	devstackLog("启动 %d 个服务 (auth/media/user/history/favorite/library/gateway)...", len(services))

	// ---- 并行启动 6 个 subprocess ----
	procs := make([]*running, 0, len(services))
	for _, svc := range services {
		r, err := startSubprocess(svc)
		if err != nil {
			devstackErr("启动 %s 失败: %v", svc.Name, err)
			shutdownAll(procs)
			os.Exit(1)
		}
		procs = append(procs, r)
	}

	// ---- 并行 TCP 探测端口 ready ----
	if !waitAllReady(ctx, procs, readyTimeout) {
		devstackErr("有服务未在 %s 内 ready, 停止全部", readyTimeout)
		shutdownAll(procs)
		os.Exit(1)
	}

	printBanner()

	// ---- 监听子进程崩溃 ----
	crashCh := make(chan crashEvent, len(procs))
	for _, p := range procs {
		go func(p *running) {
			<-p.exitedCh
			if ctx.Err() != nil {
				// 主进程已在 shutdown 阶段, 子进程退出是预期, 不算崩溃
				return
			}
			crashCh <- crashEvent{proc: p, err: p.exitErr}
		}(p)
	}

	// ---- 等信号或崩溃 ----
	select {
	case <-ctx.Done():
		devstackLog("收到 Ctrl+C / SIGTERM, 反向停止服务...")
	case ev := <-crashCh:
		if ev.err != nil {
			devstackErr("%s 异常退出: %v, 停止其余服务...", ev.proc.svc.Name, ev.err)
		} else {
			devstackErr("%s 意外退出 (exit 0), 停止其余服务...", ev.proc.svc.Name)
		}
		stop() // 触发 ctx done, 让 crash 监听 goroutine 退出
	}

	shutdownAll(procs)
	devstackOK("全部服务已停止, bye 👋")
}

// buildAll 串行 go build 6 个 binary 到 bin/。
// 利用 Go 编译缓存, 源码无变化时秒级完成。
func buildAll(ctx context.Context) error {
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("创建 %s 失败: %w", binDir, err)
	}

	devstackLog("编译 %d 个 binaries 到 %s/ ...", len(services), binDir)
	start := time.Now()

	for _, svc := range services {
		if err := ctx.Err(); err != nil {
			return err
		}
		binPath := filepath.Join(binDir, svc.Name)
		cmd := exec.CommandContext(ctx, "go", "build", "-o", binPath, svc.Path)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build %s: %w", svc.Name, err)
		}
	}

	devstackOK("编译完成 (%.1fs)", time.Since(start).Seconds())
	return nil
}

// startSubprocess 启动 ./bin/<svc> 子进程。
//
// 用 Setpgid 让子进程开新 process group, shutdown 时给整个 pgroup 发信号
// (虽然 binary 通常没有子进程, 但留着安全)。
func startSubprocess(svc Service) (*running, error) {
	binPath := filepath.Join(binDir, svc.Name)
	cmd := exec.Command(binPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}

	// 启动 stdout/stderr 转发 goroutine
	go streamWithPrefix(stdout, svc)
	go streamWithPrefix(stderr, svc)

	r := &running{
		svc:      svc,
		cmd:      cmd,
		exitedCh: make(chan struct{}),
	}
	go func() {
		r.exitErr = cmd.Wait()
		close(r.exitedCh) // 多个 receiver 都能感知, 不互抢
	}()
	return r, nil
}

// streamWithPrefix 读 r 每一行, 加 [name] 彩色前缀写到主进程 stdout。
func streamWithPrefix(r io.Reader, svc Service) {
	scanner := bufio.NewScanner(r)
	// 默认 buf 64KB, 加大到 1MB 应对 JSON 日志长行
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	prefix := fmt.Sprintf("%s[%-8s]%s ", svc.Color, svc.Name, colorReset)
	for scanner.Scan() {
		fmt.Println(prefix + scanner.Text())
	}
}

// waitAllReady 并行 TCP 探测每个服务端口, 全部 ready 才返回 true。
func waitAllReady(ctx context.Context, procs []*running, timeout time.Duration) bool {
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		allOK = true
	)

	for _, p := range procs {
		wg.Add(1)
		go func(p *running) {
			defer wg.Done()
			ok, elapsed := waitPortReady(ctx, p.svc.Port, timeout)
			mu.Lock()
			defer mu.Unlock()
			if ok {
				devstackOK("%s ready on :%d (%.1fs)", p.svc.Name, p.svc.Port, elapsed.Seconds())
			} else {
				devstackErr("%s 端口 :%d 在 %s 内未 ready", p.svc.Name, p.svc.Port, timeout)
				allOK = false
			}
		}(p)
	}
	wg.Wait()
	return allOK
}

// waitPortReady 用 TCP dial 探测端口直到 LISTEN 或 timeout。
// 已知问题: 端口 LISTEN 不等于业务 ready, 但 Go HTTP server 启动后立刻 accept。
func waitPortReady(ctx context.Context, port int, timeout time.Duration) (bool, time.Duration) {
	start := time.Now()
	deadline := start.Add(timeout)
	addr := fmt.Sprintf("localhost:%d", port)

	for {
		select {
		case <-ctx.Done():
			return false, time.Since(start)
		default:
		}
		if time.Now().After(deadline) {
			return false, time.Since(start)
		}

		conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true, time.Since(start)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// shutdownAll 反向给所有 subprocess 发 SIGTERM, 然后 shutdownGrace 内未退则升级 SIGKILL。
//
// 反向顺序: gateway (顶层) → library/favorite/history/user → media/auth (底层),
// 让顶层先拒新连接, 底层最后停 (避免顶层还在转发时底层没了)。
func shutdownAll(procs []*running) {
	// 反向 SIGTERM
	for i := len(procs) - 1; i >= 0; i-- {
		p := procs[i]
		if p.cmd == nil || p.cmd.Process == nil {
			continue
		}
		pgid := p.cmd.Process.Pid // Setpgid 让进程是新 group leader, pgid == pid
		if err := syscall.Kill(-pgid, syscall.SIGTERM); err != nil {
			if !errors.Is(err, syscall.ESRCH) {
				devstackErr("→ SIGTERM %s 失败: %v", p.svc.Name, err)
			}
			continue
		}
		devstackLog("→ SIGTERM %s", p.svc.Name)
	}

	// 等所有子进程退出 (单独 timeout, 5s 未退则 SIGKILL)
	var wg sync.WaitGroup
	for _, p := range procs {
		wg.Add(1)
		go func(p *running) {
			defer wg.Done()
			select {
			case <-p.exitedCh:
				// 优雅退出
			case <-time.After(shutdownGrace):
				if p.cmd != nil && p.cmd.Process != nil {
					devstackErr("%s %s 内未退, 升级 SIGKILL", p.svc.Name, shutdownGrace)
					pgid := p.cmd.Process.Pid
					_ = syscall.Kill(-pgid, syscall.SIGKILL)
					<-p.exitedCh // 等强杀后真正退出
				}
			}
		}(p)
	}
	wg.Wait()
}

// printBanner 打印全部 ready 后的提示横幅。
func printBanner() {
	fmt.Println()
	fmt.Printf("  %s✅ All 6 services ready%s\n", colorBold+colorGreen, colorReset)
	fmt.Println()
	fmt.Println("  Gateway:    http://localhost:8080")
	fmt.Println("  Health:     http://localhost:8080/health")
	fmt.Println()
	fmt.Println("  按 Ctrl+C 停止全部服务")
	fmt.Println()
}

// devstack 自身的日志辅助 (区别于 subprocess 的 [name] 前缀)。

func devstackLog(format string, args ...any) {
	log.Printf("%s[devstack]%s "+format, prependColor(colorGray, args)...)
}

func devstackOK(format string, args ...any) {
	log.Printf("%s[devstack]%s "+format, prependColor(colorGreen, args)...)
}

func devstackErr(format string, args ...any) {
	log.Printf("%s[devstack]%s "+format, prependColor(colorRed, args)...)
}

func prependColor(color string, args []any) []any {
	out := make([]any, 0, len(args)+2)
	out = append(out, color, colorReset)
	out = append(out, args...)
	return out
}
