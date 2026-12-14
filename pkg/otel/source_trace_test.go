package otel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"runtime"
	"strings"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// captureStdout 把 stdout 通路换成内存缓冲, 测试结束后换回。
func captureStdout(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := stdoutWriter
	stdoutWriter = &buf
	t.Cleanup(func() { stdoutWriter = prev })
	return &buf
}

// stdoutLines 把 stdout 缓冲解析成一行一个 JSON 对象。
func stdoutLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	sc := bufio.NewScanner(bytes.NewReader(buf.Bytes()))
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("stdout 不是一行一个 JSON: %v, 内容: %q", err, sc.Text())
		}
		out = append(out, m)
	}
	return out
}

// here 返回调用它的那一行 (用来断言日志记下的位置)。
func here() (file string, line int, function string) {
	pc, file, line, _ := runtime.Caller(1)
	return file, line, runtime.FuncForPC(pc).Name()
}

var codeKeys = []string{"code.file.path", "code.line.number", "code.function.name"}

// ⭐ WARN 及以上两路都带源码位置 (同名同值), INFO / DEBUG 两路都不带。
func TestSourceLocation_WARN两路都带_INFO两路都不带(t *testing.T) {
	buf := captureStdout(t)
	otlp, exp := newOTLPTestHandler(t)
	logger := slog.New(newLogHandler(slog.LevelDebug, otlp))

	logger.Debug("调试")
	logger.Info("普通")
	file, line, fn := here()
	logger.Warn("需要关注") // ← 必须紧跟在 here() 下一行
	line++
	logger.Error("出错了")

	lines := stdoutLines(t, buf)
	records := exp.all()
	if len(lines) != 4 || len(records) != 4 {
		t.Fatalf("期望两路各 4 条, stdout %d / OTLP %d", len(lines), len(records))
	}
	for i := range 2 { // DEBUG / INFO
		for _, k := range codeKeys {
			if _, ok := lines[i][k]; ok {
				t.Errorf("stdout 第 %d 条 (%v) 不该带 %s", i, lines[i]["level"], k)
			}
			if _, ok := attrOf(records[i], k); ok {
				t.Errorf("OTLP 第 %d 条 (%s) 不该带 %s", i, records[i].SeverityText(), k)
			}
		}
		if _, ok := lines[i]["source"]; ok {
			t.Errorf("stdout 第 %d 条不该带 slog 默认的 source 字段", i)
		}
	}
	for i := 2; i < 4; i++ { // WARN / ERROR
		for _, k := range codeKeys {
			if _, ok := lines[i][k]; !ok {
				t.Errorf("stdout 第 %d 条 (%v) 缺 %s, 实际: %v", i, lines[i]["level"], k, lines[i])
			}
			if _, ok := attrOf(records[i], k); !ok {
				t.Errorf("OTLP 第 %d 条 (%s) 缺 %s", i, records[i].SeverityText(), k)
			}
		}
		if _, ok := lines[i]["source"]; ok {
			t.Errorf("stdout 第 %d 条不该另有 source 字段 (位置只用 code.* 一套名字)", i)
		}
	}

	// 两路的值一致, 且就是写日志的那一行
	warnOut, warnRec := lines[2], records[2]
	if got := warnOut["code.file.path"]; got != file {
		t.Errorf("stdout code.file.path = %v, 期望 %s", got, file)
	}
	if got := warnOut["code.line.number"]; got != float64(line) {
		t.Errorf("stdout code.line.number = %v, 期望 %d", got, line)
	}
	if got := warnOut["code.function.name"]; got != fn {
		t.Errorf("stdout code.function.name = %v, 期望 %s", got, fn)
	}
	if v, _ := attrOf(warnRec, "code.file.path"); v.AsString() != file {
		t.Errorf("OTLP code.file.path = %q, 期望 %s", v.AsString(), file)
	}
	if v, _ := attrOf(warnRec, "code.line.number"); v.AsInt64() != int64(line) {
		t.Errorf("OTLP code.line.number = %d, 期望 %d", v.AsInt64(), line)
	}
	if v, _ := attrOf(warnRec, "code.function.name"); v.AsString() != fn {
		t.Errorf("OTLP code.function.name = %q, 期望 %s", v.AsString(), fn)
	}
}

// 带 group 的 logger 记 WARN: 位置仍在顶层, 不被套进 group。
func TestSourceLocation_group下仍在顶层(t *testing.T) {
	buf := captureStdout(t)
	logger := slog.New(newLogHandler(slog.LevelInfo, nil)).WithGroup("db")

	logger.Warn("慢查询", "rows", 3)

	m := stdoutLines(t, buf)[0]
	if _, ok := m["code.file.path"]; !ok {
		t.Errorf("group 下的 WARN 缺顶层 code.file.path: %v", m)
	}
	if db, _ := m["db"].(map[string]any); db["rows"] != float64(3) {
		t.Errorf("group 结构被破坏: %v", m)
	}
}

// 没有位置 (记录的 PC 为 0, 如封装拿不到业务调用方时) 两路都不写位置, 不写空串冒充。
func TestSourceLocation_PC为0时两路都不写(t *testing.T) {
	buf := captureStdout(t)
	otlp, exp := newOTLPTestHandler(t)
	h := newLogHandler(slog.LevelInfo, otlp)

	r := slog.NewRecord(time.Now(), slog.LevelWarn, "位置未知", 0)
	if err := h.Handle(context.Background(), r); err != nil {
		t.Fatal(err)
	}

	for _, k := range codeKeys {
		if _, ok := stdoutLines(t, buf)[0][k]; ok {
			t.Errorf("stdout 不该写 %s", k)
		}
		if _, ok := attrOf(exp.all()[0], k); ok {
			t.Errorf("OTLP 不该写 %s", k)
		}
	}
}

// spanCtx 开一个有效 span, 返回带它的 ctx 与它的 id。
func spanCtx(t *testing.T) (context.Context, string, string) {
	t.Helper()
	tp := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	ctx, span := tp.Tracer("test").Start(context.Background(), "op")
	t.Cleanup(func() { span.End() })
	sc := span.SpanContext()
	return ctx, sc.TraceID().String(), sc.SpanID().String()
}

// ⭐ stdout 带 trace_id / span_id (有 span 时才带); OTLP 侧由 otelslog 写进记录本身的 TraceId / SpanId。
func TestStdout带trace_id与span_id(t *testing.T) {
	buf := captureStdout(t)
	otlp, exp := newOTLPTestHandler(t)
	logger := slog.New(newLogHandler(slog.LevelInfo, otlp))
	ctx, traceID, spanID := spanCtx(t)

	logger.InfoContext(ctx, "有链路")
	logger.Info("没有链路")

	lines := stdoutLines(t, buf)
	if lines[0]["trace_id"] != traceID || lines[0]["span_id"] != spanID {
		t.Errorf("stdout trace_id / span_id = %v / %v, 期望 %s / %s", lines[0]["trace_id"], lines[0]["span_id"], traceID, spanID)
	}
	for _, k := range []string{"trace_id", "span_id"} {
		if _, ok := lines[1][k]; ok {
			t.Errorf("没有 span 时 stdout 不该带 %s", k)
		}
	}
	rec := exp.all()[0]
	if rec.TraceID().String() != traceID || rec.SpanID().String() != spanID {
		t.Errorf("OTLP 记录的 TraceId / SpanId = %s / %s, 期望 %s / %s", rec.TraceID(), rec.SpanID(), traceID, spanID)
	}
	// OTLP 侧不重复成属性 (平台按记录的 TraceId 关联)
	if _, ok := attrOf(rec, "trace_id"); ok {
		t.Error("OTLP 侧不该另有 trace_id 属性")
	}
}

// trace_id 在 group 与 With 之下仍在顶层; With 的属性照常保留。
func TestStdout带trace_id_group与With之下仍在顶层(t *testing.T) {
	buf := captureStdout(t)
	ctx, traceID, _ := spanCtx(t)
	logger := slog.New(newLogHandler(slog.LevelInfo, nil)).With("service", "media").WithGroup("db").With("table", "anime")

	logger.InfoContext(ctx, "查询完成", "rows", 2)

	m := stdoutLines(t, buf)[0]
	if m["trace_id"] != traceID {
		t.Errorf("trace_id 应在顶层, 实际: %v", m)
	}
	if m["service"] != "media" {
		t.Errorf("With 属性丢了: %v", m)
	}
	db, _ := m["db"].(map[string]any)
	if db["table"] != "anime" || db["rows"] != float64(2) {
		t.Errorf("group 结构不对: %v", m)
	}
	if _, nested := db["trace_id"]; nested {
		t.Error("trace_id 被套进了 group")
	}
}

// stdout 每行仍是合法 JSON, 且不出现重复的键 (位置字段与 trace 字段各只一份)。
func TestStdout没有重复键(t *testing.T) {
	buf := captureStdout(t)
	ctx, _, _ := spanCtx(t)
	slog.New(newLogHandler(slog.LevelInfo, nil)).WarnContext(ctx, "检查")

	line := strings.TrimSpace(buf.String())
	for _, k := range append([]string{"trace_id", "span_id"}, codeKeys...) {
		if n := strings.Count(line, `"`+k+`":`); n != 1 {
			t.Errorf("%s 出现 %d 次: %s", k, n, line)
		}
	}
}
