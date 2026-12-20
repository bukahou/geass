package server

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/bukahou/geass/pkg/identity"
)

// headerUserID 是 gateway 验签后注入的用户标识 header。
//
// ⚠️ 这个常量在 internal/gateway/middleware 里也有一份 (MetadataKeyUserID)。
// 重复是必要的: pkg/ 不能 import internal/ (Go 编译期禁止, 也违反本仓分层),
// 而访问日志又确实需要它。改动时两处必须同步。
const headerUserID = identity.HeaderUserID

// withAccessLog 记录每个请求一条访问日志。
//
// # 为什么有了 trace 还要访问日志
//
// span 回答"请求走了哪些服务、每跳多久", 访问日志回答"这一次具体是谁、
// 打了什么、结果如何"。两者互补: 排障时先用日志按 status/user_id 筛出问题
// 请求, 再拿它的 trace_id 跳进链路看细节。
//
// trace_id 不必手写 —— 本中间件包在 withTracing 【外层】, 此时 ctx 里已有 span,
// otelslog 会自动把 TraceId / SpanId 填进日志记录。
//
// # 级别策略
//
//	5xx → ERROR  服务端故障, 需要人介入
//	4xx → INFO   客户端问题 (含 Connect 的 not_found → 404), 是正常业务流程
//	其余 → INFO
//
// 4xx 刻意【不记 WARN】: geass 是媒体站, "查不到某个资源"是高频正常事件,
// 记成 WARN 会让告警噪声淹没真正值得看的东西。ERROR/WARN 应该少到每条都值得看。
//
// ⭐ 调用方中途断开 (浏览器跳页 / 上游取消) 记 499 + INFO, 见 loggedStatus。
func withAccessLog(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !shouldObserve(r) {
			handler.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		recorder := &responseRecorder{ResponseWriter: w, status: http.StatusOK}
		handler.ServeHTTP(recorder, r)
		status := loggedStatus(recorder.status, r.Context().Err())

		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"bytes", recorder.written,
		}
		// 只在验签通过时才有值; 公开端点与未登录请求不带这个字段
		if userID := r.Header.Get(headerUserID); userID != "" {
			attrs = append(attrs, "user_id", userID)
		}

		msg := messageForStatus(status) + " " + operationName(r.URL.Path)
		logAccess(r.Context(), levelForStatus(status), msg, attrs)
	})
}

// logAccess 写一条访问日志, 记录的 PC 为 0 (不取调用位置)。
//
// 经 slog.Log 写的话位置永远是上面那一行, 5xx 的 ERROR 每条都带同一个没有信息量的 code.*;
// pkg/otel 对 PC 为 0 的记录两路 (stdout 与 OTLP) 都不写位置, 业务代码的 WARN 及以上照常带。
// Handle 的错误与 slog.Logger.Log 一样不处理: 日志本身写不出去时没有更好的去处。
func logAccess(ctx context.Context, level slog.Level, msg string, attrs []any) {
	logger := slog.Default()
	if !logger.Enabled(ctx, level) {
		return
	}
	rec := slog.NewRecord(time.Now(), level, msg, 0)
	rec.Add(attrs...)
	_ = logger.Handler().Handle(ctx, rec)
}

// StatusClientClosedRequest 是「调用方在拿到响应之前就断开了」的状态码。
//
// 499 不在 RFC 里: 它起源于 nginx, Connect 协议沿用它表示 canceled ——
// 用它而不是自造一个, 日志与 Connect 生态 (网关的错误映射) 同一套语义。
const StatusClientClosedRequest = 499

// loggedStatus 决定访问日志里记哪个状态码。
//
// ⭐ 调用方已断开 (请求 ctx 被取消) 而 handler 报了 5xx ⇒ 记 499。
//
// # 为什么在这里统一改, 而不是让各服务把取消报成 canceled
//
// 下游 (media / user …) 把查库等错误一律包成 Internal —— 包括"调用方走了,
// 查询随 ctx 一起被取消"。于是浏览器一次跳页, 正在路上的请求全部变成
// ERROR + 500 (2026-10-19 生产: 一次跳页 = media 14 条 + gateway 18 条 ERROR)。
// 那是调用方的正常行为, 不是故障; 记成 ERROR 会让每条 ERROR 都值得看这件事失效,
// 也污染错误率。取消是【请求 ctx】的属性, 与业务代码无关 —— 在这一处判断,
// 所有服务一次覆盖, ⛔ 不必去改每个服务的错误包装。
//
// ⚠️ 只改写 5xx: 调用方断开前 handler 已经成功写出的 2xx/4xx 照实记录。
// ⚠️ 只认 context.Canceled: DeadlineExceeded 是超时, 那是要看的问题, 照常记 5xx。
// 本仓服务器不在关停时取消请求 ctx (只调 Shutdown), 所以这里的取消只来自调用方。
func loggedStatus(status int, ctxErr error) int {
	if status >= http.StatusInternalServerError && errors.Is(ctxErr, context.Canceled) {
		return StatusClientClosedRequest
	}
	return status
}

// levelForStatus 把 HTTP 状态码映射成日志级别。
func levelForStatus(status int) slog.Level {
	if status >= http.StatusInternalServerError {
		return slog.LevelError
	}
	return slog.LevelInfo
}

// ============ 操作名与结果语义 ============

// maxOperationSegment 限制单个 path 段的长度, 见 operationName 的基数说明。
const maxOperationSegment = 32

// safeSegment 匹配"看起来像我们自己端点"的 path 段。
//
// 刻意收紧到小写字母开头 + 字母数字连字符: 扫描器打的 `/wp-admin/setup-config.php`
// `/.env` `/api/v1/../../etc/passwd` 之类都会被挡在外面 —— 见 operationName 的基数说明。
var safeSegment = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// unknownOperation 是无法安全推导操作名时的占位符。
//
// ⚠️ 必须是【常量】而不是回落到原始 path: 日志的 msg 会进 ClickHouse 并被按值聚合,
// 把任意外部输入拼进 msg 等于把基数控制权交给扫描器 —— 一个爬虫刷一万个随机路径
// 就能造出一万种 msg。
const unknownOperation = "未知路径"

// operationName 从请求路径推导出稳定的操作标识, 用于访问日志的 msg。
//
// 两种形态:
//
//	REST (对外):   /api/favorite/list                     → favorite.list
//	gRPC (服务间): /favorite.v1.FavoriteService/List       → favorite.List
//
// 自动推导而非维护一张 path→名称 的映射表: 映射表会漂移 (加了端点忘了加映射),
// 而推导规则一旦写对就永远跟着实际路由走。
//
// 命名风格对齐 OTel span name 的惯例 (`<资源>.<操作>"), 将来做 SLO 时
// 可以直接按这个标识聚合, 不必再解析 path。
//
// # 基数控制 (这是本函数最容易写错的地方)
//
// 推导结果会进 msg, 而 msg 在日志后端是被聚合的维度。任何"把外部输入原样带进 msg"
// 的写法都会让扫描器决定我们的日志基数。所以这里【只接受形状正确的路径】,
// 其余一律折叠成常量 unknownOperation —— 宁可少一点信息, 不可让基数失控。
//
// 【已知残留, 有意接受】: 形状正确但并非真实路由的路径 (如 /api/aaa/bbb) 仍会
// 得到 "aaa.bbb"。要彻底堵死就得让 pkg/server 知道各服务注册了哪些路由 ——
// 那意味着六个服务各维护一张路由表, 而路由表【必然漂移】(加端点忘了加表项),
// 换来的收益却有限: 同一条日志里的 `path` 字段本来就原样记录了外部输入,
// 基数敞口早已存在, msg 只是它的一个受限子集。
//
// 相比之下, 折叠掉畸形路径 (穿越 / 编码 / 超长 / 大小写不符) 是纯收益 ——
// 那才是扫描器的真实画像。
func operationName(path string) string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return unknownOperation
	}

	// gRPC / Connect: <包>.<版本>.<Service>/<Method>
	if service, method, ok := strings.Cut(trimmed, "/"); ok && strings.Contains(service, ".") {
		pkg, _, _ := strings.Cut(service, ".")
		if isSafeSegment(pkg) && isSafeMethod(method) {
			return pkg + "." + method
		}
		return unknownOperation
	}

	segments := strings.Split(trimmed, "/")

	// ⚠️ 必须校验【每一段】而不只是末两段。
	// 只看末两段时 /api/../../etc/passwd 会被推导成 "etc.passwd" —— 末两段形状完全合法,
	// 中间的 ".." 被跳过了。这条是测试抓出来的, 不是想出来的。
	for _, seg := range segments {
		if !isSafeSegment(seg) {
			return unknownOperation
		}
	}

	// REST: /api/<资源>/<操作>
	if len(segments) >= 3 && segments[0] == "api" {
		// 取【末两段】而非固定第 2、3 段: /api/account/oidc/callback 这类
		// 多层路径下, 有意义的是 oidc.callback 而不是 account.oidc。
		return segments[len(segments)-2] + "." + segments[len(segments)-1]
	}

	// 单段路径 (/health 等)
	if len(segments) == 1 {
		return segments[0]
	}

	return unknownOperation
}

func isSafeSegment(s string) bool {
	return len(s) > 0 && len(s) <= maxOperationSegment && safeSegment.MatchString(s)
}

// isSafeMethod 校验 gRPC 方法名 (首字母大写的驼峰, 如 List / ListByIDs)。
func isSafeMethod(s string) bool {
	if len(s) == 0 || len(s) > maxOperationSegment {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if i == 0 {
				return false // 必须大写开头
			}
		default:
			return false
		}
	}
	return true
}

// messageForStatus 把状态码翻译成【有语义的】日志 msg 前缀。
//
// 改这个之前先读一遍为什么: 此前所有请求 —— 200、404、504 —— msg 一律是"请求完成"。
// 结果是生产上一条真实的网关超时长这样:
//
//	{"level":"ERROR","msg":"请求完成","status":504,"duration_ms":10004}
//
// 级别是对的, 但 msg 说了假话; 而日志面板通常只渲染 msg, 于是事故期间看到的
// 是一万行"请求完成"。实测某两小时窗口内 gateway 的日志 99.9% msg 完全相同。
//
// 404 单独一档而不并入"请求被拒绝": geass 是媒体站, "查不到某个资源"是高频正常
// 事件, 跟 401/403 那种"权限出问题"完全不是一回事, 混在一起会分不清
// "爬虫在扫不存在的路径"和"真实用户权限异常"。
func messageForStatus(status int) string {
	switch {
	case status >= http.StatusInternalServerError:
		return "请求失败"
	case status == http.StatusNotFound:
		return "资源不存在"
	case status == StatusClientClosedRequest:
		// 单独一档: 调用方自己走了, 既不是"被拒绝"也不是故障
		return "客户端已取消"
	case status >= http.StatusBadRequest:
		return "请求被拒绝"
	default:
		return "请求完成"
	}
}

// ============ ResponseWriter 包装 ============

// responseRecorder 包装 http.ResponseWriter 以捕获状态码与响应字节数。
//
// # 为什么必须透传可选接口
//
// http.ResponseWriter 只是最小接口, 真实实现还带 Flusher / Hijacker /
// ReaderFrom。一旦被朴素地包一层, 这些能力就断了 —— 表现为流式响应不刷新、
// 连接接管失败、sendfile 优化失效。本仓 4 个 driver 全部启用了 h2c
// (SetUnencryptedHTTP2), Connect 的多协议支持依赖 HTTP/2, 所以这不是理论风险。
//
// 两条兜底都做:
//   - Unwrap(): Go 1.20+ 的 http.ResponseController 靠它找到底层实现
//   - 显式实现三个接口: 兼容仍在做直接类型断言的旧代码
//
// headerWritten 记响应头是否已经发出 (之后状态码就改不了了), 给 panic 兜底判断还能不能回错误 (见 withRecover)。
type responseRecorder struct {
	http.ResponseWriter
	status        int
	written       int64
	headerWritten bool
}

func (w *responseRecorder) WriteHeader(status int) {
	w.status = status
	// 1xx (101 除外) 是中间响应, 发完仍可再写最终状态码
	if status >= http.StatusOK || status == http.StatusSwitchingProtocols {
		w.headerWritten = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseRecorder) Write(b []byte) (int, error) {
	w.headerWritten = true
	n, err := w.ResponseWriter.Write(b)
	w.written += int64(n)
	return n, err
}

// Unwrap 让 http.ResponseController 能拿到底层 ResponseWriter。
func (w *responseRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush 透传流式刷新 (SSE / 流式 RPC 依赖)。刷新会把还没发的响应头一起发出。
func (w *responseRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		w.headerWritten = true
		f.Flush()
	}
}

// Hijack 透传连接接管 (WebSocket 等依赖)。接管之后连接不归 net/http 管, 也就回不了错误响应 (按已发出算)。
func (w *responseRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		w.headerWritten = true
		return h.Hijack()
	}
	return nil, nil, errors.New("server: 底层 ResponseWriter 不支持 Hijack")
}

// ReadFrom 透传 sendfile 快路径; 底层不支持时退回逐块拷贝。
//
// 注意这里不能直接 io.Copy(w.ResponseWriter, src) —— 那样会绕过本包装的
// Write, 导致 written 计数丢失。退化路径用 io.Copy(w, src) 走自己的 Write。
func (w *responseRecorder) ReadFrom(src io.Reader) (int64, error) {
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		w.headerWritten = true
		n, err := rf.ReadFrom(src)
		w.written += n
		return n, err
	}
	return io.Copy(struct{ io.Writer }{w}, src)
}

// 编译期断言: 保证包装器实现了所有需要透传的接口。
// 少一个都会在这里报错, 而不是等到生产上某个流式接口莫名不工作。
var (
	_ http.ResponseWriter = (*responseRecorder)(nil)
	_ http.Flusher        = (*responseRecorder)(nil)
	_ http.Hijacker       = (*responseRecorder)(nil)
	_ io.ReaderFrom       = (*responseRecorder)(nil)
)
