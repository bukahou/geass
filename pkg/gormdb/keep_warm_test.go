package gormdb

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

const (
	warmFailMessage    = "数据库连接保温失败: 没能凑够热连接, 之后继续按间隔重试, 恢复前不再重复记录"
	warmRecoverMessage = "数据库连接保温恢复正常"
)

// newTestWarmer 造一个手动推进的保温器 (不起后台协程), 池的上限是 maxOpen。
func newTestWarmer(t *testing.T, server *fakeServer, maxOpen int, metrics *poolMetrics) *connWarmer {
	t.Helper()
	db := sql.OpenDB(&limitedConnector{Connector: server, limit: time.Second})
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxOpen)
	t.Cleanup(func() { _ = db.Close() })
	return &connWarmer{db: db, cfg: keepWarmConfigFor(maxOpen), metrics: metrics}
}

// ⭐ 一轮之后有 3 条互不相同的热连接, 每条都探过一次; 再来一轮不新建。上限比 3 小时以上限为准。
func TestKeepWarm_凑够并逐条探活(t *testing.T) {
	for _, c := range []struct{ maxOpen, want int }{{8, 3}, {3, 3}, {2, 2}, {1, 1}} {
		server := &fakeServer{}
		w := newTestWarmer(t, server, c.maxOpen, nil)
		w.round(context.Background())
		w.round(context.Background())
		if got := server.opened(); got != c.want {
			t.Errorf("上限 %d: 建了 %d 条, 期望 %d", c.maxOpen, got, c.want)
		}
		for _, conn := range server.all() {
			if conn.pingCount() != 2 {
				t.Errorf("上限 %d: 第 %d 条探了 %d 次, 期望每轮 1 次共 2 次", c.maxOpen, conn.id, conn.pingCount())
			}
		}
		if s := w.db.Stats(); s.Idle != c.want || s.InUse != 0 {
			t.Errorf("上限 %d: 空闲 %d 在用 %d, 期望 %d / 0", c.maxOpen, s.Idle, s.InUse, c.want)
		}
	}
}

// 探活不通的那条被关掉并补上新的, 好的留着。
func TestKeepWarm_坏连接换新(t *testing.T) {
	rec := captureSlog(t)
	server := &fakeServer{}
	w := newTestWarmer(t, server, 8, nil)
	w.round(context.Background())

	server.onPing = func(_ context.Context, c *fakeConn) error {
		if c.id == 2 {
			return errors.New("探活不通")
		}
		return nil
	}
	w.round(context.Background())

	assertAliveIDs(t, server, 1, 3, 4)
	if n := len(recordsOf(rec, "数据库连接保温: 有连接探活不通, 已换新")); n != 1 {
		t.Errorf("换新应留 1 条日志, 实际 %d", n)
	}
}

// 探活卡住: 到时限就当坏的换掉, 不会一直占着连接。
func TestKeepWarm_探活卡住按时返回(t *testing.T) {
	server := &fakeServer{}
	w := newTestWarmer(t, server, 2, nil)
	w.cfg.pingLimit = 30 * time.Millisecond
	w.round(context.Background())
	server.onPing = func(ctx context.Context, c *fakeConn) error {
		if c.id == 1 {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	start := time.Now()
	w.round(context.Background())
	if took := time.Since(start); took > time.Second {
		t.Errorf("这一轮用了 %v, 探活时限没起作用", took)
	}
	assertAliveIDs(t, server, 2, 3)
}

// 快到寿命的在探活时换掉, 不等连接池把一批同龄的同时回收。
func TestKeepWarm_快到寿命的换新(t *testing.T) {
	server := &fakeServer{}
	w := newTestWarmer(t, server, 8, nil)
	w.round(context.Background())
	w.cfg.retireAge = 0
	w.round(context.Background())
	assertAliveIDs(t, server, 4, 5, 6)
}

func assertAliveIDs(t *testing.T, server *fakeServer, want ...int) {
	t.Helper()
	var got []int
	for _, c := range server.alive() {
		got = append(got, c.id)
	}
	if len(got) != len(want) {
		t.Fatalf("留着的连接 = %v, 期望 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("留着的连接 = %v, 期望 %v", got, want)
		}
	}
}

// 被请求占着的连接算作热的: 都在用时不探, 也不当成故障。
func TestKeepWarm_连接都在用时跳过(t *testing.T) {
	rec := captureSlog(t)
	server := &fakeServer{}
	w := newTestWarmer(t, server, 2, nil)
	for range 2 {
		conn, err := w.db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
	}
	start := time.Now()
	w.round(context.Background())
	if took := time.Since(start); took > time.Second {
		t.Errorf("等了 %v, 应直接跳过", took)
	}
	if server.opened() != 2 || w.failing || len(rec.records) != 0 {
		t.Errorf("应什么都不做: 建了 %d 条, failing=%v, 日志 %d 条", server.opened(), w.failing, len(rec.records))
	}
}

// ⭐ 连不上库: 只在变坏与恢复时各记一条, 中间每轮不重复; 恢复后重新凑够。
func TestKeepWarm_连不上时不刷屏(t *testing.T) {
	var down atomic.Bool
	down.Store(true)
	server := &fakeServer{onConnect: func(context.Context) error {
		if down.Load() {
			return errors.New("连接被拒绝")
		}
		return nil
	}}
	w := newTestWarmer(t, server, 8, nil)
	rec := captureSlog(t)
	for range 5 {
		w.round(context.Background())
	}
	if n := len(recordsOf(rec, warmFailMessage)); n != 1 {
		t.Errorf("连续 5 轮连不上, WARN %d 条, 期望 1", n)
	}
	for _, r := range rec.records {
		if r.Level > slog.LevelWarn {
			t.Errorf("不该有比 WARN 更高的日志: %s", r.Message)
		}
	}
	down.Store(false)
	w.round(context.Background())
	if n := len(recordsOf(rec, warmRecoverMessage)); n != 1 {
		t.Errorf("恢复日志 %d 条, 期望 1", n)
	}
	if got := len(server.alive()); got != keepWarmConns {
		t.Errorf("恢复后有 %d 条, 期望 %d", got, keepWarmConns)
	}
}

// ⭐ 停下: 返回时协程已经退出 (之后不再探活), 正在进行的探活立即中断。
func TestKeepWarm_停下后协程退出(t *testing.T) {
	pinging := make(chan struct{}, 8)
	server := &fakeServer{onPing: func(ctx context.Context, _ *fakeConn) error {
		pinging <- struct{}{}
		<-ctx.Done() // 卡住, 直到被停下
		return ctx.Err()
	}}
	db := sql.OpenDB(&limitedConnector{Connector: server, limit: time.Second})
	defer db.Close()
	rec := captureSlog(t)
	cfg := keepWarmConfig{conns: 3, interval: time.Millisecond, pingLimit: time.Hour, retireAge: time.Hour}
	stop := startKeepWarm(db, cfg, nil)
	<-pinging

	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("停不下来")
	}
	pings := 0
	for _, c := range server.all() {
		pings += c.pingCount()
	}
	time.Sleep(20 * time.Millisecond) // 间隔的 20 倍: 协程还在的话必然又探了
	for _, c := range server.all() {
		pings -= c.pingCount()
	}
	if pings != 0 {
		t.Error("停下之后还在探活")
	}
	if db.Stats().InUse != 0 {
		t.Errorf("停下后还占着 %d 条连接", db.Stats().InUse)
	}
	if n := len(recordsOf(rec, warmFailMessage)); n != 0 {
		t.Error("正常退出不该记保温失败")
	}
}

// 装配: 开着保温时启动后自己凑够常备连接, 关停函数停下保温并关掉所有连接; ForTests 不保温。
func TestOpen_保温随装配启停(t *testing.T) {
	t.Setenv(envMaxOpenConns, "")
	dsnConfig, err := mysqldriver.ParseDSN(fakeDSN)
	if err != nil {
		t.Fatal(err)
	}
	server := &fakeServer{}
	_, closeDB, err := openGormDB(&limitedConnector{Connector: server, limit: time.Second}, dsnConfig,
		openConfig{keepWarm: true, ioLimit: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "常备连接凑够", func() bool { return len(server.alive()) == keepWarmConns })
	closeDB()
	if n := len(server.alive()); n != 0 {
		t.Errorf("关停后还有 %d 条连接没关", n)
	}

	cfg := openConfig{keepWarm: true}
	ForTests(time.Minute)(&cfg)
	if cfg.keepWarm || cfg.ioLimit != time.Minute {
		t.Errorf("ForTests 应关掉保温并放宽时限, 实际 %+v", cfg)
	}
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("等不到: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// ============ 指标 ============

func newTestMetrics(t *testing.T, db *sql.DB) (*poolMetrics, func() metricdata.ResourceMetrics) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })
	metrics, err := registerPoolMetrics(mp, db, "测试池", 1)
	if err != nil {
		t.Fatal(err)
	}
	return metrics, func() metricdata.ResourceMetrics {
		var rm metricdata.ResourceMetrics
		if err := reader.Collect(context.Background(), &rm); err != nil {
			t.Fatal(err)
		}
		return rm
	}
}

func anyAttrs(attribute.Set) bool { return true }

// ⭐ 看得出「正在排队等连接」: 占满时 pending_requests 是在等的语句数, 等到之后归零并记进 wait_time;
// 没等到就取消的只归零, 不记耗时。
func TestPoolMetrics_排队与等待耗时(t *testing.T) {
	server := &fakeServer{}
	db := sql.OpenDB(&limitedConnector{Connector: server, limit: time.Second})
	defer db.Close()
	db.SetMaxOpenConns(1)
	metrics, collect := newTestMetrics(t, db)
	pool := &readRetryPool{DB: db, metrics: metrics, ioLimit: time.Second}
	pendingNow := func() int64 {
		_, dp := poolPoint(t, collect(), "db.client.connection.pending_requests", anyAttrs)
		return dp.Value
	}

	conn, err := db.Conn(context.Background()) // 占满
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan error, 2)
	go func() { results <- queryAndClose(context.Background(), pool) }()
	go func() { results <- queryAndClose(ctx, pool) }()
	waitUntil(t, "两条语句排队", func() bool { return pendingNow() == 2 })

	cancel()
	if err := <-results; !errors.Is(err, context.Canceled) {
		t.Fatalf("取消的那条应返回 Canceled, 实际 %v", err)
	}
	if got := pendingNow(); got != 1 {
		t.Errorf("取消一条后排队数 = %d, 期望 1", got)
	}
	time.Sleep(20 * time.Millisecond)
	_ = conn.Close()
	if err := <-results; err != nil {
		t.Fatal(err)
	}
	if got := pendingNow(); got != 0 {
		t.Errorf("都结束后排队数 = %d, 期望 0", got)
	}

	hist := histogramOf(t, collect(), "db.client.connection.wait_time")
	if hist.Count != 1 {
		t.Fatalf("等待耗时记了 %d 次, 期望 1 (只有等到的那条)", hist.Count)
	}
	if hist.Sum < 0.02 || hist.Sum > 5 {
		t.Errorf("等待耗时 = %v 秒, 应在 0.02 秒以上 (单位是秒)", hist.Sum)
	}
}

func queryAndClose(ctx context.Context, pool *readRetryPool) error {
	rows, err := pool.QueryContext(ctx, "SELECT id FROM ok_table")
	if err != nil {
		return err
	}
	return rows.Close()
}

func histogramOf(t *testing.T, rm metricdata.ResourceMetrics, name string) metricdata.HistogramDataPoint[float64] {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if h, ok := m.Data.(metricdata.Histogram[float64]); ok && m.Name == name && len(h.DataPoints) == 1 {
				return h.DataPoints[0]
			}
		}
	}
	t.Fatalf("没有收到 %s", name)
	return metricdata.HistogramDataPoint[float64]{}
}

// 保温重建了几次、为什么: 按原因计数; 凑不够的轮数另计。
func TestPoolMetrics_保温计数(t *testing.T) {
	var down atomic.Bool
	server := &fakeServer{onConnect: func(context.Context) error {
		if down.Load() {
			return errors.New("连接被拒绝")
		}
		return nil
	}}
	w := newTestWarmer(t, server, 8, nil)
	metrics, collect := newTestMetrics(t, w.db)
	w.metrics = metrics

	w.round(context.Background()) // 新建 3 条
	server.onPing = func(_ context.Context, c *fakeConn) error {
		if c.id == 1 {
			return errors.New("探活不通")
		}
		return nil
	}
	w.round(context.Background()) // 换掉 1 条坏的
	w.cfg.retireAge = 0
	w.round(context.Background()) // 换掉 3 条旧的
	w.cfg.retireAge = time.Hour
	down.Store(true)
	server.onPing = func(context.Context, *fakeConn) error { return errors.New("探活不通") }
	w.round(context.Background()) // 全坏且连不上

	rm := collect()
	for reason, want := range map[string]int64{reasonMissing: 3, reasonBroken: 1, reasonAged: 3} {
		if _, dp := poolPoint(t, rm, keepWarmOpenedName, attrIs(keepWarmReasonAttr, reason)); dp.Value != want {
			t.Errorf("%s = %d, 期望 %d", reason, dp.Value, want)
		}
	}
	if _, dp := poolPoint(t, rm, keepWarmFailedName, anyAttrs); dp.Value != 1 {
		t.Errorf("失败轮数 = %d, 期望 1", dp.Value)
	}
}
