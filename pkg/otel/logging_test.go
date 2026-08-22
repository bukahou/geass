package otel

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	sdklog "go.opentelemetry.io/otel/sdk/log"
)

// recordingExporter 把导出的日志留在内存里供断言。
//
// 用 SimpleProcessor 驱动它 (而非 BatchProcessor): 同步导出, 测试不必等待
// 批量窗口, 也不会出现"断言时批还没 flush"的偶发失败。
type recordingExporter struct {
	mu      sync.Mutex
	records []sdklog.Record
}

func (e *recordingExporter) Export(_ context.Context, records []sdklog.Record) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	// SDK 明确要求实现方不得保留传入的 slice, 必须拷贝
	e.records = append(e.records, records...)
	return nil
}
func (e *recordingExporter) Shutdown(context.Context) error   { return nil }
func (e *recordingExporter) ForceFlush(context.Context) error { return nil }

func (e *recordingExporter) all() []sdklog.Record {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]sdklog.Record(nil), e.records...)
}

// attrOf 取某条记录里指定 key 的属性 (找不到返回 false)。
func attrOf(r sdklog.Record, key string) (attribute.Value, bool) {
	var (
		found bool
		val   attribute.Value
	)
	r.WalkAttributes(func(kv attribute.KeyValue) bool {
		if string(kv.Key) == key {
			val, found = kv.Value, true
			return false // 停止遍历
		}
		return true
	})
	return val, found
}

// newOTLPTestHandler 造一个把日志导向内存 exporter 的 slog handler,
// 结构与生产完全一致 (同一个 newOTLPHandler)。
func newOTLPTestHandler(t *testing.T) (slog.Handler, *recordingExporter) {
	t.Helper()
	exp := &recordingExporter{}
	provider := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewSimpleProcessor(exp)),
	)
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	return newOTLPHandler("test-scope", provider), exp
}

// TestFanoutWritesBothSides 保证一条日志同时到达两条通路。
// 对应验收项 5: kubectl logs 仍有 JSON 输出 (fan-out 没把 stdout 弄丢)。
func TestFanoutWritesBothSides(t *testing.T) {
	var buf bytes.Buffer
	otlp, exp := newOTLPTestHandler(t)
	logger := slog.New(newFanoutHandler(
		slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: logLevel}),
		otlp,
	))

	logger.Info("服务监听中", "port", 9002)

	if !strings.Contains(buf.String(), "服务监听中") {
		t.Errorf("stdout 侧缺失日志, 实际输出: %q", buf.String())
	}
	if got := len(exp.all()); got != 1 {
		t.Errorf("OTLP 侧应有 1 条记录, 实际 %d 条", got)
	}
}

// TestFanoutWithAttrs 守住 fanoutHandler 最容易写错的地方。
//
// 若 WithAttrs 只转发给部分子 handler (或转发后未重新组装), 属性就会只出现在
// 一条通路里。这种 bug 平时两侧都"看起来正常", 只有比对 stdout 与 ClickHouse
// 时才会暴露 —— 所以用测试锁死。
func TestFanoutWithAttrs(t *testing.T) {
	var buf bytes.Buffer
	otlp, exp := newOTLPTestHandler(t)
	logger := slog.New(newFanoutHandler(
		slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: logLevel}),
		otlp,
	)).With("service", "media")

	logger.Info("查询完成")

	if !strings.Contains(buf.String(), `"service":"media"`) {
		t.Errorf("stdout 侧丢失 With 属性, 实际: %q", buf.String())
	}
	records := exp.all()
	if len(records) != 1 {
		t.Fatalf("OTLP 侧应有 1 条记录, 实际 %d 条", len(records))
	}
	v, ok := attrOf(records[0], "service")
	if !ok {
		t.Fatal("OTLP 侧丢失 With 属性 —— WithAttrs 未逐个转发给子 handler")
	}
	if v.AsString() != "media" {
		t.Errorf("OTLP 侧 service = %q, 期望 media", v.AsString())
	}
}

// TestFanoutWithGroup 同理守 WithGroup。
func TestFanoutWithGroup(t *testing.T) {
	var buf bytes.Buffer
	otlp, exp := newOTLPTestHandler(t)
	logger := slog.New(newFanoutHandler(
		slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: logLevel}),
		otlp,
	)).WithGroup("db").With("rows", 24)

	logger.Info("查询完成")

	if !strings.Contains(buf.String(), `"db":{"rows":24}`) {
		t.Errorf("stdout 侧 group 结构不符, 实际: %q", buf.String())
	}
	records := exp.all()
	if len(records) != 1 {
		t.Fatalf("OTLP 侧应有 1 条记录, 实际 %d 条", len(records))
	}
	// otelslog 把 group 表达成 MAP 类型的嵌套属性 (key="db", 值为 map),
	// 而非点号拼接的扁平 key —— 结构得以保留, 平台侧能还原层级。
	v, ok := attrOf(records[0], "db")
	if !ok {
		t.Fatal("OTLP 侧丢失 group 属性 —— WithGroup 未逐个转发给子 handler")
	}
	if v.Type() != attribute.MAP {
		t.Errorf("group 属性类型 = %v, 期望 MAP (嵌套结构)", v.Type())
	}
}

// TestSeverityTextContract 验证平台侧契约: SeverityText ⊆ {DEBUG,INFO,WARN,ERROR}。
//
// 对应验收项 2。平台 Agent 每 10 分钟自检一次, 出现预期外取值会报 ERROR,
// 所以在本地就锁死, 不等上集群才发现。
func TestSeverityTextContract(t *testing.T) {
	allowed := map[string]bool{"DEBUG": true, "INFO": true, "WARN": true, "ERROR": true}

	for _, tc := range []struct {
		level slog.Level
		want  string
	}{
		{slog.LevelInfo, "INFO"},
		{slog.LevelWarn, "WARN"},
		{slog.LevelError, "ERROR"},
	} {
		otlp, exp := newOTLPTestHandler(t)
		slog.New(otlp).Log(context.Background(), tc.level, "契约检查")

		records := exp.all()
		if len(records) != 1 {
			t.Fatalf("级别 %v: 应有 1 条记录, 实际 %d 条", tc.level, len(records))
		}
		got := records[0].SeverityText()
		if got != tc.want {
			t.Errorf("级别 %v: SeverityText = %q, 期望 %q", tc.level, got, tc.want)
		}
		if !allowed[got] {
			t.Errorf("SeverityText %q 不在平台契约允许集合内", got)
		}
	}
}

// TestAttributeTypePreserved 验证属性类型不被字符串化。
//
// 对应验收项 3: LogAttributes['port'] 必须是数字形态而非 "9002" 字符串。
func TestAttributeTypePreserved(t *testing.T) {
	otlp, exp := newOTLPTestHandler(t)
	slog.New(otlp).Info("服务监听中", "port", 9002)

	records := exp.all()
	if len(records) != 1 {
		t.Fatalf("应有 1 条记录, 实际 %d 条", len(records))
	}
	v, ok := attrOf(records[0], "port")
	if !ok {
		t.Fatal("未找到 port 属性")
	}
	if v.Type() != attribute.INT64 {
		t.Errorf("port 属性类型 = %v, 期望 INT64 (不应被字符串化)", v.Type())
	}
	if v.AsInt64() != 9002 {
		t.Errorf("port = %d, 期望 9002", v.AsInt64())
	}
}

// TestStdoutStaysJSON 保证 stdout 侧仍是可机器解析的 JSON,
// 且 level 为大写 —— 与 SeverityText 契约保持一致。
func TestStdoutStaysJSON(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(newFanoutHandler(
		slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: logLevel}),
	))
	logger.Info("启动中", "port", 9002)

	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("stdout 不是合法 JSON: %v, 内容: %q", err, buf.String())
	}
	if m["level"] != "INFO" {
		t.Errorf("stdout level = %v, 期望 INFO (大写, 与 SeverityText 契约一致)", m["level"])
	}
	if m["msg"] != "启动中" {
		t.Errorf("stdout msg = %v", m["msg"])
	}
}

// TestFanoutHandlesSubHandlerFailure 保证单个子 handler 失败不影响其余。
//
// 现实意义: OTLP 侧出错 (Collector 挂了) 时, stdout 那条仍要写出去 ——
// 排障时它比上报更重要。
func TestFanoutHandlesSubHandlerFailure(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(newFanoutHandler(
		&failingHandler{},
		slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: logLevel}),
	))

	logger.Error("下游不可用", "err", "connection refused")

	if !strings.Contains(buf.String(), "下游不可用") {
		t.Errorf("子 handler 失败导致 stdout 也丢日志, 实际: %q", buf.String())
	}
}

type failingHandler struct{}

func (failingHandler) Enabled(context.Context, slog.Level) bool  { return true }
func (failingHandler) Handle(context.Context, slog.Record) error { return context.Canceled }
func (h failingHandler) WithAttrs([]slog.Attr) slog.Handler      { return h }
func (h failingHandler) WithGroup(string) slog.Handler           { return h }
