package otel

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"
)

func TestParseInstrumentations(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    []Instrumentation
		wantErr bool
	}{
		// ⭐ 不设 = 现在的行为: 一项都不开
		{"未设置 = 全关", "", nil, false},
		{"只有空白 = 全关", "  ", nil, false},
		{"单项", "db", []Instrumentation{InstrumentDB}, false},
		{"三项", "db,redis,metrics", []Instrumentation{InstrumentDB, InstrumentRedis, InstrumentMetrics}, false},
		{"空格与空项忽略", " db , ,metrics ", []Instrumentation{InstrumentDB, InstrumentMetrics}, false},
		{"重复项无害", "redis,redis", []Instrumentation{InstrumentRedis}, false},
		{"大小写不敏感", "DB,Redis", []Instrumentation{InstrumentDB, InstrumentRedis}, false},
		// ⛔ 写错了要启动即炸: 静默当成「没开」, 症状与「开了但没数据」一样, 没人会发现
		{"未知项报错", "db,mysql", nil, true},
		{"拼写错误报错", "metric", nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseInstrumentations(c.raw)
			if c.wantErr {
				if err == nil {
					t.Fatalf("应报错, 实际得到 %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if len(got) != len(c.want) {
				t.Fatalf("得到 %v, 期望 %v", got, c.want)
			}
			for _, i := range c.want {
				if !got[i] {
					t.Errorf("缺 %q (得到 %v)", i, got)
				}
			}
		})
	}
}

// resetInstrumentations 让每个测试从「Init 之前」的状态开始, 结束后复原。
func resetInstrumentations(t *testing.T) {
	t.Helper()
	setInstrumentations(nil)
	t.Cleanup(func() { setInstrumentations(nil) })
}

// Init 之前 (测试、没调 Init 的工具) 一律关。
func TestInstrumentationEnabled_Init之前全关(t *testing.T) {
	resetInstrumentations(t)
	for _, i := range []Instrumentation{InstrumentDB, InstrumentRedis, InstrumentMetrics} {
		if InstrumentationEnabled(i) {
			t.Errorf("%q 在 Init 之前就开了", i)
		}
	}
}

// ⭐ 名单写错: Init 返回错误 (调用方拒绝启动), 有没有配端点都一样。
func TestInit_名单写错拒绝启动(t *testing.T) {
	resetInstrumentations(t)
	restore := slog.Default()
	t.Cleanup(func() { slog.SetDefault(restore) })

	t.Setenv(instrumentEnv, "db,mysql")
	os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if _, err := Init(context.Background()); err == nil {
		t.Fatal("没配端点时名单写错也应报错")
	}

	_, addr := startFakeCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+addr)
	if _, err := Init(context.Background()); err == nil {
		t.Fatal("配了端点时名单写错应报错")
	}
}

// 没配端点 = 不上报: 名单里写了也全关 (开了也没处送)。
func TestInit_没配端点时全关(t *testing.T) {
	resetInstrumentations(t)
	restore := slog.Default()
	t.Cleanup(func() { slog.SetDefault(restore) })

	t.Setenv(instrumentEnv, "db,redis,metrics")
	os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	shutdown, err := Init(context.Background())
	if err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	for _, i := range []Instrumentation{InstrumentDB, InstrumentRedis, InstrumentMetrics} {
		if InstrumentationEnabled(i) {
			t.Errorf("没配端点, %q 却开了", i)
		}
	}
}

// 配了端点: 名单里的开, 不在名单里的关。
func TestInit_按名单开启(t *testing.T) {
	resetInstrumentations(t)
	restore := slog.Default()
	t.Cleanup(func() { slog.SetDefault(restore) })

	_, addr := startFakeCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+addr)
	t.Setenv("OTEL_SERVICE_NAME", "geass-test")
	t.Setenv(instrumentEnv, "db,redis")
	shutdown, err := Init(context.Background())
	if err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(ctx)
	})
	if !InstrumentationEnabled(InstrumentDB) || !InstrumentationEnabled(InstrumentRedis) {
		t.Error("db、redis 应开启")
	}
	if InstrumentationEnabled(InstrumentMetrics) {
		t.Error("metrics 不在名单里, 不应开启")
	}
}

// ⭐ 不设名单 = 现在的行为: 配了端点也一项不开。
func TestInit_不设名单全关(t *testing.T) {
	resetInstrumentations(t)
	restore := slog.Default()
	t.Cleanup(func() { slog.SetDefault(restore) })

	_, addr := startFakeCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+addr)
	t.Setenv(instrumentEnv, "")
	shutdown, err := Init(context.Background())
	if err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	for _, i := range []Instrumentation{InstrumentDB, InstrumentRedis, InstrumentMetrics} {
		if InstrumentationEnabled(i) {
			t.Errorf("没设名单, %q 却开了", i)
		}
	}
}
