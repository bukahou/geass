package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// captureLogs 把 slog 默认 logger 换成写内存的 JSON handler, 返回缓冲区。
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	restore := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(restore) })
	return &buf
}

// lastEntry 解析缓冲区里最后一条日志。
func lastEntry(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) == 0 || lines[0] == "" {
		t.Fatal("没有产生任何日志")
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &m); err != nil {
		t.Fatalf("日志不是合法 JSON: %v, 内容: %q", err, lines[len(lines)-1])
	}
	return m
}

// TestAccessLogFields 验证访问日志记录了约定的字段。
func TestAccessLogFields(t *testing.T) {
	buf := captureLogs(t)

	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("hello"))
		},
	)))
	t.Cleanup(srv.Close)

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/anime/detail", nil)
	req.Header.Set(headerUserID, "270054")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	_ = resp.Body.Close()

	entry := lastEntry(t, buf)
	for k, want := range map[string]any{
		"msg":     "请求完成 anime.detail",
		"method":  "POST",
		"path":    "/api/anime/detail",
		"status":  float64(http.StatusCreated),
		"bytes":   float64(5),
		"user_id": "270054",
	} {
		if entry[k] != want {
			t.Errorf("字段 %s = %v, 期望 %v", k, entry[k], want)
		}
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Error("缺少 duration_ms 字段")
	}
}

// TestAccessLogOmitsUserIDWhenAbsent 未登录请求不应带空的 user_id 字段。
func TestAccessLogOmitsUserIDWhenAbsent(t *testing.T) {
	buf := captureLogs(t)
	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) },
	)))
	t.Cleanup(srv.Close)

	resp, err := srv.Client().Get(srv.URL + "/api/anime/query")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	_ = resp.Body.Close()

	if _, ok := lastEntry(t, buf)["user_id"]; ok {
		t.Error("未登录请求不应出现 user_id 字段")
	}
}

// TestAccessLogLevelByStatus 验证级别映射。
//
// 4xx 刻意记 INFO 而非 WARN: geass 是媒体站, Connect 的 not_found 会映射成
// 404, "查不到某个资源"是高频正常事件, 记成 WARN 会淹没真正值得看的告警。
func TestAccessLogLevelByStatus(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{
		{http.StatusOK, "INFO"},
		{http.StatusNotFound, "INFO"},     // Connect not_found → 404, 业务正常流程
		{http.StatusUnauthorized, "INFO"}, // 未登录, 也是正常流程
		{http.StatusInternalServerError, "ERROR"},
		{http.StatusBadGateway, "ERROR"},
	} {
		buf := captureLogs(t)
		srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status) },
		)))
		resp, err := srv.Client().Get(srv.URL + "/api/x")
		if err != nil {
			t.Fatalf("请求失败: %v", err)
		}
		_ = resp.Body.Close()
		srv.Close()

		if got := lastEntry(t, buf)["level"]; got != tc.want {
			t.Errorf("status %d → level %v, 期望 %v", tc.status, got, tc.want)
		}
	}
}

// TestAccessLogSkipsNoiseTraffic 验证与 withTracing 共用的过滤生效。
func TestAccessLogSkipsNoiseTraffic(t *testing.T) {
	buf := captureLogs(t)
	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) },
	)))
	t.Cleanup(srv.Close)

	// 健康检查
	resp, _ := srv.Client().Get(srv.URL + healthPath)
	_ = resp.Body.Close()
	// CORS 预检
	req, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/anime/query", nil)
	resp2, _ := srv.Client().Do(req)
	_ = resp2.Body.Close()

	if s := strings.TrimSpace(buf.String()); s != "" {
		t.Errorf("噪声流量不应产生访问日志, 实际: %q", s)
	}

	// 对照: 正常请求必须有日志
	resp3, _ := srv.Client().Get(srv.URL + "/api/anime/query")
	_ = resp3.Body.Close()
	if strings.TrimSpace(buf.String()) == "" {
		t.Error("正常请求应产生访问日志")
	}
}

// TestAccessLogDefaultStatus 处理器不显式 WriteHeader 时应记 200。
//
// 这是 net/http 的隐式行为: 直接 Write 会自动补 200 而不调 WriteHeader,
// 若包装器初始值不设 200, 这类响应会被记成 0。
func TestAccessLogDefaultStatus(t *testing.T) {
	buf := captureLogs(t)
	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) },
	)))
	t.Cleanup(srv.Close)

	resp, _ := srv.Client().Get(srv.URL + "/api/x")
	_ = resp.Body.Close()

	if got := lastEntry(t, buf)["status"]; got != float64(http.StatusOK) {
		t.Errorf("未显式 WriteHeader 时 status = %v, 期望 200", got)
	}
}

// ============ ResponseWriter 接口透传 ============
//
// 这是本中间件唯一的真风险: 包装器若吞掉 Flusher/Hijacker/ReaderFrom,
// 流式响应、连接接管、sendfile 都会坏 —— 且不会在编译期暴露, 只会在生产上
// 表现为"某个接口莫名不工作"。本仓 4 个 driver 全部启用 h2c, 所以必须守住。

// TestResponseRecorderFlusher 验证流式刷新可透传。
func TestResponseRecorderFlusher(t *testing.T) {
	var flushed bool
	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			f, ok := w.(http.Flusher)
			if !ok {
				t.Error("包装后丢失 http.Flusher —— 流式响应会坏")
				return
			}
			_, _ = w.Write([]byte("chunk"))
			f.Flush()
			flushed = true
		},
	)))
	t.Cleanup(srv.Close)

	resp, err := srv.Client().Get(srv.URL + "/api/stream")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	if !flushed {
		t.Error("Flush 未被执行")
	}
}

// TestResponseRecorderHijacker 验证连接接管可透传。
func TestResponseRecorderHijacker(t *testing.T) {
	var hijackable bool
	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			_, hijackable = w.(http.Hijacker)
			w.WriteHeader(http.StatusOK)
		},
	)))
	t.Cleanup(srv.Close)

	resp, _ := srv.Client().Get(srv.URL + "/api/ws")
	_ = resp.Body.Close()

	if !hijackable {
		t.Error("包装后丢失 http.Hijacker —— WebSocket 等连接接管会坏")
	}
}

// plainReader 是只实现 io.Reader 的包装, 不带 WriteTo。
//
// 为什么需要它: io.Copy 的快路径优先级是"源的 WriterTo" > "目标的 ReaderFrom"。
// strings.Reader 实现了 WriterTo, 所以 io.Copy(w, strings.NewReader(...)) 会走
// src.WriteTo(w) → 落到 w.Write, 【根本不经过 ReadFrom】。
// 用它剥掉 WriterTo, 才能真正逼 io.Copy 去调目标的 ReadFrom。
type plainReader struct{ r io.Reader }

func (p plainReader) Read(b []byte) (int, error) { return p.r.Read(b) }

// TestResponseRecorderReadFrom 验证 ReadFrom 路径也正确计数。
//
// 若 ReadFrom 直接返回 rf.ReadFrom(src) 而不累加 written, 字节数会绕过本包装
// 而丢失 —— 日志里 bytes 恒为 0。已反向验证: 去掉计数后本测试报 bytes=0。
func TestResponseRecorderReadFrom(t *testing.T) {
	buf := captureLogs(t)
	body := strings.Repeat("x", 1024)
	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.Copy(w, plainReader{strings.NewReader(body)})
		},
	)))
	t.Cleanup(srv.Close)

	resp, _ := srv.Client().Get(srv.URL + "/api/file")
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	if got := lastEntry(t, buf)["bytes"]; got != float64(len(body)) {
		t.Errorf("bytes = %v, 期望 %d —— ReadFrom 路径未正确计数", got, len(body))
	}
}

// TestResponseRecorderWritePathCounts 覆盖另一条路径 (源带 WriteTo → 走 Write)。
func TestResponseRecorderWritePathCounts(t *testing.T) {
	buf := captureLogs(t)
	body := strings.Repeat("y", 512)
	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.Copy(w, strings.NewReader(body)) // strings.Reader 带 WriteTo
		},
	)))
	t.Cleanup(srv.Close)

	resp, _ := srv.Client().Get(srv.URL + "/api/file")
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	if got := lastEntry(t, buf)["bytes"]; got != float64(len(body)) {
		t.Errorf("bytes = %v, 期望 %d", got, len(body))
	}
}

// TestResponseRecorderUnwrap 验证 http.ResponseController 能穿透包装。
//
// Go 1.20+ 起标准库与第三方 (如 Connect) 越来越多改用 ResponseController
// 而非直接类型断言, 它依赖 Unwrap() 找到底层实现。
func TestResponseRecorderUnwrap(t *testing.T) {
	// ⚠️⚠️ 结果必须走 channel, ⛔ 不能用普通变量。
	//
	// Flush() 【自己就会把响应头发出去】。于是客户端可能在 Flush 返回之前
	// 就拿到响应头、让 Get 返回, 测试随即读到那个【尚未赋值】的变量 ——
	// 得到 false, 报"Unwrap 缺失", 而实际上 Unwrap 好好的。
	//
	// 这不是理论风险: 2026-09-05 CI 上同一个 commit 的两次 build & vet
	// 一过一挂(push 绿 / pull_request 红)。本地 -count=300 复现 4 次,
	// -race 直接报 DATA RACE。
	//
	// ⛔ flaky 的门禁比没有门禁更糟 —— 它教会所有人"重跑一下就好了",
	// 于是真正的失败也会被重跑掉。
	result := make(chan error, 1)
	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			// Flush 通过 ResponseController 调用 —— 它会沿 Unwrap 链找 Flusher。
			// ⭐ 发送发生在 Flush 返回【之后】, 而测试阻塞等这个值,
			// 所以同步与响应头何时到达无关。
			result <- http.NewResponseController(w).Flush()
		},
	)))
	t.Cleanup(srv.Close)

	resp, err := srv.Client().Get(srv.URL + "/api/x")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	_ = resp.Body.Close()

	select {
	case flushErr := <-result:
		if flushErr != nil {
			t.Errorf("http.ResponseController 无法穿透包装 —— "+
				"Unwrap() 缺失或有误: %v", flushErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handler 未回传结果")
	}
}

// TestAccessLogCarriesTraceContext 守住中间件包裹顺序。
//
// # 这个测试存在的理由
//
// 曾经把顺序写成 withAccessLog(withTracing(h)) 上线, 结果日志一切正常、
// 上报正常, 唯独 ClickHouse 里 TraceId 全是空 —— trace 与 log 关联失效,
// 而两侧信号各自看都健康, 极难察觉。
//
// 根因: otelhttp 是把带 span 的【新 request】传给内层 handler, 不修改原对象
// (http.Request 不可变)。访问日志若在外层, 读到的是尚未注入 span 的旧 ctx。
//
// 本测试直接断言"访问日志执行时 ctx 里有有效 span", 顺序一写反立即失败。
func TestAccessLogCarriesTraceContext(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	var spanSeen bool
	// 探针放在与 withAccessLog 完全相同的位置: 紧贴 handler 外侧
	probe := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
			spanSeen = trace.SpanContextFromContext(r.Context()).IsValid()
		})
	}

	// 与生产完全一致的包裹方式 (见 server.go 的 Run)
	srv := httptest.NewServer(withTracing(probe(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) },
	)), false))
	t.Cleanup(srv.Close)

	resp, err := srv.Client().Get(srv.URL + "/api/anime/query")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	_ = resp.Body.Close()

	if !spanSeen {
		t.Error("访问日志位置读不到 span —— 包裹顺序写反了, TraceId 会全空")
	}
}

// TestOperationName 覆盖操作名推导的两种形态与【所有回落分支】。
//
// 回落分支比正常分支更值得测: 正常分支写错了会立刻在日志里看出来,
// 而回落分支写错 (把外部输入原样带进 msg) 要等到扫描器上门才暴露, 且表现为
// 日志后端基数爆炸 —— 那时候已经产生成本了。
func TestOperationName(t *testing.T) {
	cases := []struct{ path, want string }{
		// REST 对外端点
		{"/api/favorite/list", "favorite.list"},
		{"/api/anime/detail", "anime.detail"},
		{"/api/anime/used-tags", "anime.used-tags"},
		// 多层路径取末两段 —— account.oidc 没意义, oidc.callback 才有
		{"/api/account/oidc/callback", "oidc.callback"},
		// gRPC / Connect 服务间调用
		{"/favorite.v1.FavoriteService/List", "favorite.List"},
		{"/media.anime.v1.AnimeService/ListByIDs", "media.ListByIDs"},
		// 单段
		{"/health", "health"},

		// ↓ 以下全部必须折叠成常量, 否则扫描器就掌握了我们的日志基数
		{"/wp-admin/setup-config.php", unknownOperation},
		{"/.env", unknownOperation},
		{"/api/../../etc/passwd", unknownOperation},
		{"/api/anime/detail%00", unknownOperation},
		{"/api/Anime/Detail", unknownOperation},                     // 大写不是我们的端点风格
		{"/api/anime/" + strings.Repeat("x", 40), unknownOperation}, // 超长段
		{"/", unknownOperation},
		{"", unknownOperation},
		{"/favorite.v1.FavoriteService/list", unknownOperation}, // gRPC 方法必须大写开头
	}
	for _, c := range cases {
		if got := operationName(c.path); got != c.want {
			t.Errorf("operationName(%q) = %q, 期望 %q", c.path, got, c.want)
		}
	}
}

// TestOperationNameBoundsCardinality 是【对照实验】: 大量畸形路径的推导结果
// 必须收敛到常量。
//
// 单靠上面那张表证明不了这一点 —— 表里的用例是我挑的, 而真实扫描器的花样
// 是我想不全的。这条直接对"结果集大小"下断言, 不依赖我能否穷举攻击形态。
//
// ⚠️ 这条测试【第一版给过假信心】: 当时的模板全是畸形路径, 而实现只校验末两段,
// 于是 /api/../../etc/passwd → "etc.passwd" 这个真 bug 没被这条测出来 (是上面
// 那张表抓到的)。测"结果集大小"必须配合覆盖真实形状的输入, 否则只是自证。
func TestOperationNameBoundsCardinality(t *testing.T) {
	distinct := map[string]struct{}{}
	for i := range 1000 {
		for _, tmpl := range []string{
			"/admin%d.php", "/.git/%d/config", "/api/v%d/../secret",
			"/API/Anime/Detail%d", "/%d", "/api/anime/detail/../../%d",
		} {
			distinct[operationName(fmt.Sprintf(tmpl, i))] = struct{}{}
		}
	}
	// 允许少量合法形状被扫到 (如 /api/x/y 恰好形状正确), 但不能随输入线性增长
	if len(distinct) > 3 {
		t.Errorf("1000 个扫描器路径产生了 %d 种 msg, 基数没有被收敛: %v", len(distinct), distinct)
	}
	t.Logf("6000 个畸形路径 → %d 种取值: %v", len(distinct), distinct)
}

// TestAccessLogMessageBySemantics 验证 msg 随结果变化, 且四档互不相同。
//
// "互不相同"是关键断言: 如果哪天有人把 404 并回"请求被拒绝", 这里会红。
func TestAccessLogMessageBySemantics(t *testing.T) {
	cases := []struct {
		status    int
		wantMsg   string
		wantLevel string
	}{
		{http.StatusOK, "请求完成 anime.detail", "INFO"},
		{http.StatusNotFound, "资源不存在 anime.detail", "INFO"},
		{http.StatusUnauthorized, "请求被拒绝 anime.detail", "INFO"},
		{http.StatusGatewayTimeout, "请求失败 anime.detail", "ERROR"},
	}
	seen := map[string]struct{}{}
	for _, c := range cases {
		buf := captureLogs(t)
		srv := httptest.NewServer(withAccessLog(http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(c.status) },
		)))
		resp, err := srv.Client().Post(srv.URL+"/api/anime/detail", "application/json", nil)
		if err != nil {
			t.Fatalf("请求失败: %v", err)
		}
		_ = resp.Body.Close()
		srv.Close()

		entry := lastEntry(t, buf)
		if entry["msg"] != c.wantMsg {
			t.Errorf("status %d: msg = %v, 期望 %q", c.status, entry["msg"], c.wantMsg)
		}
		if entry["level"] != c.wantLevel {
			t.Errorf("status %d: level = %v, 期望 %q", c.status, entry["level"], c.wantLevel)
		}
		seen[c.wantMsg] = struct{}{}
	}
	if len(seen) != len(cases) {
		t.Errorf("四档 msg 出现重复, 只有 %d 种取值 —— 分档就失去意义了", len(seen))
	}
}

// TestAccessLogClientCanceled 钉住「调用方断开 ≠ 服务端故障」。
//
// 复现生产 2026-10-19 的形状: 浏览器跳页 → 请求 ctx 被取消 → 查库随之失败 →
// 服务把它包成 Internal 写出 500。期望记 499 + INFO, 而不是 ERROR。
func TestAccessLogClientCanceled(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		cancel     bool
		wantStatus float64
		wantMsg    string
		wantLevel  string
	}{
		{"调用方断开 + 500 ⇒ 499", http.StatusInternalServerError, true, 499, "客户端已取消 media.ListByOrder", "INFO"},
		// 阴性对照: 同样的 500, 调用方没走 ⇒ 仍是故障
		{"未断开的 500 照常是故障", http.StatusInternalServerError, false, 500, "请求失败 media.ListByOrder", "ERROR"},
		// 断开前已成功写出的照实记录, ⛔ 不把成功改写成取消
		{"断开但已写出 200 ⇒ 不改写", http.StatusOK, true, 200, "请求完成 media.ListByOrder", "INFO"},
		{"断开但已写出 404 ⇒ 不改写", http.StatusNotFound, true, 404, "资源不存在 media.ListByOrder", "INFO"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := captureLogs(t)
			h := withAccessLog(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
			}))
			ctx, cancel := context.WithCancel(context.Background())
			if c.cancel {
				cancel()
			} else {
				defer cancel()
			}
			req := httptest.NewRequest(http.MethodPost, "/media.movie.v1.MovieService/ListByOrder", nil).WithContext(ctx)
			h.ServeHTTP(httptest.NewRecorder(), req)

			entry := lastEntry(t, buf)
			if entry["status"] != c.wantStatus || entry["msg"] != c.wantMsg || entry["level"] != c.wantLevel {
				t.Errorf("得到 status=%v msg=%v level=%v, 期望 %v / %q / %s",
					entry["status"], entry["msg"], entry["level"], c.wantStatus, c.wantMsg, c.wantLevel)
			}
		})
	}
}

// TestAccessLogDeadlineStaysFailure 超时 ≠ 取消: 超时是要看的问题, 照常记 5xx + ERROR。
func TestAccessLogDeadlineStaysFailure(t *testing.T) {
	buf := captureLogs(t)
	h := withAccessLog(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/v2/browse/library", nil).WithContext(ctx)
	h.ServeHTTP(httptest.NewRecorder(), req)

	if entry := lastEntry(t, buf); entry["status"] != float64(504) || entry["level"] != "ERROR" {
		t.Errorf("超时被改写了: status=%v level=%v, 期望 504 / ERROR", entry["status"], entry["level"])
	}
}

// TestAccessLogMessageIsNotConstant 直接钉死本次修复要解决的那个问题:
// 修复前 200 和 504 的 msg 都是"请求完成"。
func TestAccessLogMessageIsNotConstant(t *testing.T) {
	if messageForStatus(http.StatusOK) == messageForStatus(http.StatusGatewayTimeout) {
		t.Fatal("200 与 504 的 msg 相同 —— 这正是修复前的行为 (一条 504 写着\"请求完成\")")
	}
}

// TestOperationNameKnownResidual 把【有意接受的残留】钉成测试, 而不是留在注释里。
//
// 形状正确但并非真实路由的路径仍会产出对应的操作名 —— 这是 operationName 文档里
// 说明过的取舍 (堵死它要求各服务维护路由表, 而路由表必然漂移;
// 同一条日志的 `path` 字段本来就原样记录外部输入, 基数敞口早已存在)。
//
// 写成测试的意义: 将来若有人以为这是 bug 而"顺手修掉", 会先看到这条说明;
// 若哪天决定改为白名单, 这条会红, 提醒同步更新文档里的取舍说明。
func TestOperationNameKnownResidual(t *testing.T) {
	if got := operationName("/api/aaa/bbb"); got != "aaa.bbb" {
		t.Errorf("形状正确的未知路由: 得到 %q, 当前设计预期 %q (若已改为路由白名单, 请同步更新 operationName 的文档)", got, "aaa.bbb")
	}
}

// recordingHandler 记下收到的每条记录 (看 PC 用)。
type recordingHandler struct{ records *[]slog.Record }

func (h recordingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h recordingHandler) Handle(_ context.Context, r slog.Record) error {
	*h.records = append(*h.records, r)
	return nil
}
func (h recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordingHandler) WithGroup(string) slog.Handler      { return h }

// ⭐ 访问日志不带调用位置: 记录的 PC 为 0 (位置只会是本中间件那一行, 没有信息量)。
// pkg/otel 对 PC 为 0 的记录两路 (stdout 与 OTLP) 都不写 code.* (见 pkg/otel 的 TestSourceLocation_PC为0时两路都不写);
// 5xx 的 ERROR 也一样。阳性对照: 处理函数里的业务 WARN 照常带位置 (PC 不为 0)。
func TestAccessLog不带调用位置_业务WARN照常带(t *testing.T) {
	var records []slog.Record
	restore := slog.Default()
	slog.SetDefault(slog.New(recordingHandler{records: &records}))
	t.Cleanup(func() { slog.SetDefault(restore) })

	srv := httptest.NewServer(withAccessLog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.WarnContext(r.Context(), "业务告警")
		w.WriteHeader(http.StatusInternalServerError)
	})))
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL + "/api/x")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	_ = resp.Body.Close()

	if len(records) != 2 {
		t.Fatalf("应有 2 条记录 (业务 WARN + 访问日志), 实际 %d", len(records))
	}
	warn, access := records[0], records[1]
	if warn.Level != slog.LevelWarn || warn.PC == 0 {
		t.Errorf("对照: 业务 WARN 应带调用位置 (PC 不为 0), 实际 level=%v pc=%d", warn.Level, warn.PC)
	}
	if access.Level != slog.LevelError || access.PC != 0 {
		t.Errorf("5xx 访问日志应是 ERROR 且不带调用位置 (PC 为 0), 实际 level=%v pc=%d", access.Level, access.PC)
	}
}
