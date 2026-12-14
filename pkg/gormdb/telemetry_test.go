package gormdb

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/plugin/opentelemetry/tracing"
)

// fakeDSN 只用来让方言解析出地址与库名 (连接走假驱动, 不会连它)。
const fakeDSN = "user:password@tcp(db.example:4000)/geass?parseTime=true"

// fakeDialector 用假驱动的连接, 但带一个 DSN —— 与生产 mysql.Open(dsn) 同样解析出 DSNConfig。
func fakeDialector(t *testing.T) (gorm.Dialector, *sql.DB) {
	t.Helper()
	registerFakeDriver.Do(func() { sql.Register("gormdb-fake", fakeDriver{}) })
	sqlDB, err := sql.Open("gormdb-fake", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return mysql.New(mysql.Config{DSN: fakeDSN, Conn: sqlDB, SkipInitializeWithVersion: true}), sqlDB
}

func spanRecorder(t *testing.T) (*tracetest.SpanRecorder, *sdktrace.TracerProvider) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	return rec, tp
}

func findOKByName(ctx context.Context, db *gorm.DB) error {
	var rows []rowModel
	return db.WithContext(ctx).Table("ok_table").Where("name = ?", paramSentinel).Find(&rows).Error
}

func spanAttr(s sdktrace.ReadOnlySpan, key attribute.Key) (attribute.Value, bool) {
	for _, kv := range s.Attributes() {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return attribute.Value{}, false
}

// assertNoSentinel 任何属性、事件里都不许出现参数值。
func assertNoSentinel(t *testing.T, s sdktrace.ReadOnlySpan) {
	t.Helper()
	for _, kv := range s.Attributes() {
		if strings.Contains(kv.Value.Emit(), paramSentinel) {
			t.Errorf("段 %q 的属性 %s 带了参数值: %s", s.Name(), kv.Key, kv.Value.Emit())
		}
	}
	for _, ev := range s.Events() {
		for _, kv := range ev.Attributes {
			if strings.Contains(kv.Value.Emit(), paramSentinel) {
				t.Errorf("段 %q 的事件 %s 带了参数值: %s", s.Name(), kv.Key, kv.Value.Emit())
			}
		}
	}
}

// ⭐ 开了数据库段: 每条语句一段 client span, 挂在请求的段下面; 语句只留占位符, 不带参数值;
// 带上库、地址、端口 (语义约定的 db.namespace / server.address / server.port)。
func TestOpen_数据库段不带参数值(t *testing.T) {
	rec, tp := spanRecorder(t)
	dialector, _ := fakeDialector(t)
	db, err := openGormDB(dialector, openConfig{tracerProvider: tp})
	if err != nil {
		t.Fatal(err)
	}

	ctx, parent := tp.Tracer("test").Start(context.Background(), "请求")
	if err := findOKByName(ctx, db); err != nil {
		t.Fatal(err)
	}
	parent.End()

	var dbSpans []sdktrace.ReadOnlySpan
	for _, s := range rec.Ended() {
		if s.SpanKind() == trace.SpanKindClient {
			dbSpans = append(dbSpans, s)
		}
	}
	if len(dbSpans) != 1 {
		t.Fatalf("应有 1 段数据库段, 实际 %d 段", len(dbSpans))
	}
	s := dbSpans[0]
	if s.Parent().SpanID() != parent.SpanContext().SpanID() {
		t.Error("数据库段没有挂在请求段下面")
	}
	q, ok := spanAttr(s, "db.query.text")
	if !ok || !strings.Contains(q.AsString(), "?") {
		t.Errorf("db.query.text 应保留占位符, 实际 %q", q.AsString())
	}
	assertNoSentinel(t, s)

	want := map[attribute.Key]string{
		"db.system.name": "mysql",
		"db.namespace":   "geass",
		"server.address": "db.example",
		"server.port":    "4000",
	}
	for key, v := range want {
		got, ok := spanAttr(s, key)
		if !ok || got.Emit() != v {
			t.Errorf("%s = %q, 期望 %q", key, got.Emit(), v)
		}
	}
}

// 语句出错: 段标 Error 并记异常事件 (定位用), 同样不带参数值。
func TestOpen_语句出错的段标Error(t *testing.T) {
	rec, tp := spanRecorder(t)
	dialector, _ := fakeDialector(t)
	db, err := openGormDB(dialector, openConfig{tracerProvider: tp})
	if err != nil {
		t.Fatal(err)
	}
	if err := findMissingByName(context.Background(), db); err == nil {
		t.Fatal("假驱动应报错")
	}
	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("应有 1 段, 实际 %d", len(spans))
	}
	if spans[0].Status().Code != codes.Error {
		t.Errorf("出错的段应标 Error, 实际 %v", spans[0].Status())
	}
	var hasException bool
	for _, ev := range spans[0].Events() {
		hasException = hasException || ev.Name == "exception"
	}
	if !hasException {
		t.Error("出错的段应有 exception 事件")
	}
	assertNoSentinel(t, spans[0])
}

// 阳性对照: 插件不加 WithoutQueryVariables 时, 同一条查询的段必然带参数值 ——
// 证明上面的「没有」是关掉的结果, 不是装置看不见。
func TestOpen_阳性对照_插件默认带参数值(t *testing.T) {
	rec, tp := spanRecorder(t)
	db := openFakeDB(t, 0)
	if err := db.Use(tracing.NewPlugin(tracing.WithTracerProvider(tp), tracing.WithoutMetrics())); err != nil {
		t.Fatal(err)
	}
	if err := findOKByName(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("应有 1 段, 实际 %d", len(spans))
	}
	if q, _ := spanAttr(spans[0], "db.query.text"); !strings.Contains(q.AsString(), paramSentinel) {
		t.Errorf("插件默认应带参数值, 实际 %q", q.AsString())
	}
}

// 没开数据库段: 一段都不出 (即使全局有 TracerProvider)。
func TestOpen_没开时不出数据库段(t *testing.T) {
	rec, tp := spanRecorder(t)
	dialector, _ := fakeDialector(t)
	db, err := openGormDB(dialector, openConfig{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, parent := tp.Tracer("test").Start(context.Background(), "请求")
	if err := findOKByName(ctx, db); err != nil {
		t.Fatal(err)
	}
	parent.End()
	if n := len(rec.Ended()); n != 1 {
		t.Errorf("只应有请求段 1 段, 实际 %d 段", n)
	}
}

// 开了数据库段后, 「数据库语句出错」的日志位置仍是业务调用方 (插件的回调不在调用栈上)。
func TestOpen_开了数据库段日志位置不变(t *testing.T) {
	_, tp := spanRecorder(t)
	logs := captureSlog(t)
	dialector, _ := fakeDialector(t)
	db, err := openGormDB(dialector, openConfig{tracerProvider: tp})
	if err != nil {
		t.Fatal(err)
	}
	line, err := findFromMissingTable(context.Background(), db)
	if err == nil {
		t.Fatal("假驱动应报错")
	}
	var warns int
	for _, r := range logs.records {
		if r.Message == "数据库语句出错" {
			warns++
			assertBusinessCaller(t, r, line, "findFromMissingTable")
		}
	}
	if warns != 1 {
		t.Fatalf("应记 1 条「数据库语句出错」, 实际 %d 条", warns)
	}
}

// ============ 连接池指标 ============

// poolPoint 取一个指标里属性满足条件的那个点。
func poolPoint(t *testing.T, rm metricdata.ResourceMetrics, name string, match func(attribute.Set) bool) (metricdata.Sum[int64], metricdata.DataPoint[int64]) {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("%s 应是 Sum (UpDownCounter), 实际 %T", name, m.Data)
			}
			for _, dp := range sum.DataPoints {
				if match(dp.Attributes) {
					return sum, dp
				}
			}
		}
	}
	t.Fatalf("没有收到 %s 的目标数据点", name)
	return metricdata.Sum[int64]{}, metricdata.DataPoint[int64]{}
}

func attrIs(key attribute.Key, want string) func(attribute.Set) bool {
	return func(s attribute.Set) bool {
		v, ok := s.Value(key)
		return ok && v.AsString() == want
	}
}

// ⭐ 连接池按语义约定 db.client.connection.* 报 (平台按这些名字与属性认): 在用 / 空闲 / 上限 / 空闲上限,
// 非单调 Sum (UpDownCounter), 池名用约定推荐的「地址:端口/库名」。
func TestOpen_连接池指标(t *testing.T) {
	t.Setenv(envMaxOpenConns, "")
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })

	dialector, sqlDB := fakeDialector(t)
	if _, err := openGormDB(dialector, openConfig{meterProvider: mp}); err != nil {
		t.Fatal(err)
	}
	conn, err := sqlDB.Conn(context.Background()) // 占住一条连接: 在用 = 1
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	const pool = "db.example:4000/geass"
	isPool := attrIs("db.client.connection.pool.name", pool)

	sum, used := poolPoint(t, rm, "db.client.connection.count", func(s attribute.Set) bool {
		return isPool(s) && attrIs("db.client.connection.state", "used")(s)
	})
	if sum.IsMonotonic {
		t.Error("db.client.connection.count 应是非单调 Sum (UpDownCounter)")
	}
	if used.Value != 1 {
		t.Errorf("在用 = %d, 期望 1", used.Value)
	}
	_, idle := poolPoint(t, rm, "db.client.connection.count", func(s attribute.Set) bool {
		return isPool(s) && attrIs("db.client.connection.state", "idle")(s)
	})
	if idle.Value != 0 {
		t.Errorf("空闲 = %d, 期望 0", idle.Value)
	}
	if _, maxPoint := poolPoint(t, rm, "db.client.connection.max", isPool); maxPoint.Value != defaultMaxOpenConns {
		t.Errorf("上限 = %d, 期望 %d", maxPoint.Value, defaultMaxOpenConns)
	}
	if _, idleMax := poolPoint(t, rm, "db.client.connection.idle.max", isPool); idleMax.Value != defaultMaxIdleConns {
		t.Errorf("空闲上限 = %d, 期望 %d", idleMax.Value, defaultMaxIdleConns)
	}
}

// ⭐ 地址与端口分开 (语义约定里 server.address 只是主机名, 端口在 server.port);
// 池名按约定推荐的「地址:端口/库名」。
func TestDBTargetOf(t *testing.T) {
	cases := []struct {
		name      string
		dialector gorm.Dialector
		want      dbTarget
		wantPool  string
	}{
		{"主机名:端口", mysql.Open("u:p@tcp(db.example:4000)/geass"), dbTarget{host: "db.example", port: 4000, name: "geass"}, "db.example:4000/geass"},
		{"IPv6", mysql.Open("u:p@tcp([2001:db8::1]:3306)/geass"), dbTarget{host: "2001:db8::1", port: 3306, name: "geass"}, "[2001:db8::1]:3306/geass"},
		{"unix socket 没有端口", mysql.Open("u:p@unix(/tmp/mysql.sock)/geass"), dbTarget{host: "/tmp/mysql.sock", name: "geass"}, "/tmp/mysql.sock/geass"},
		{"取不到 DSN", mysql.New(mysql.Config{}), dbTarget{}, "unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := dbTargetOf(c.dialector)
			if got != c.want {
				t.Errorf("dbTargetOf = %+v, 期望 %+v", got, c.want)
			}
			if p := got.poolName(); p != c.wantPool {
				t.Errorf("poolName = %q, 期望 %q", p, c.wantPool)
			}
		})
	}
}
