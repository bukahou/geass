package gormdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// 保温: 每个进程常备几条热连接, 定期探一次, 坏的丢掉重建。
//
// 为什么要: 新建一条到公网数据库的连接 (拨号 + TLS + 认证 + 会话参数) 比一条普通查询慢一个数量级,
// 而流量小的时候, 闲置几分钟后连接就都被回收了, 几乎每次访问都从建连开始。
const (
	keepWarmConns    = 3
	keepWarmInterval = 2 * time.Minute

	// keepWarmPingLimit 探活最多等多久。正常几十毫秒内返回, 等得比这久的当坏的换掉;
	// 比 statementLimit 短, 因为探活时占着连接。
	keepWarmPingLimit = time.Second

	// keepWarmRetireAge 用到这个年龄就在探活时换掉: 赶在 connMaxLifetime 之前,
	// 否则一批同时建的连接会同时到期, 到下一次探活之前池里一条都没有。
	keepWarmRetireAge = connMaxLifetime - keepWarmInterval - 30*time.Second
)

// 保温新开一条连接的原因 (指标 geass.db.keep_warm.opened 的属性值)。
const (
	reasonMissing = "missing"
	reasonBroken  = "broken"
	reasonAged    = "aged"
)

type keepWarmConfig struct {
	conns     int
	interval  time.Duration
	pingLimit time.Duration
	retireAge time.Duration
}

// keepWarmConfigFor 常备数不能超过连接池上限: 超过的话, 探活会等一条永远等不到的连接。
func keepWarmConfigFor(maxOpen int) keepWarmConfig {
	return keepWarmConfig{
		conns:     min(keepWarmConns, maxOpen),
		interval:  keepWarmInterval,
		pingLimit: keepWarmPingLimit,
		retireAge: keepWarmRetireAge,
	}
}

type connWarmer struct {
	db      *sql.DB
	cfg     keepWarmConfig
	metrics *poolMetrics
	// failing 上一轮没凑够: 只在「好 → 坏」与「坏 → 好」时各记一条日志, 连不上库的期间不刷屏。
	failing bool
}

// startKeepWarm 在后台开始保温 (第一轮立即开始), 返回的函数停下它并等它退出。
func startKeepWarm(db *sql.DB, cfg keepWarmConfig, metrics *poolMetrics) (stop func()) {
	w := &connWarmer{db: db, cfg: cfg, metrics: metrics}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.run(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

func (w *connWarmer) run(ctx context.Context) {
	ticker := time.NewTicker(w.cfg.interval)
	defer ticker.Stop()
	for {
		w.round(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// round 探一轮: 凑够 conns 条、逐条探活, 坏的和快到寿命的丢掉再补上。
func (w *connWarmer) round(ctx context.Context) {
	// 正在被请求使用的那几条不用探: 用着就说明是热的。
	want := w.cfg.conns - w.db.Stats().InUse
	if want <= 0 {
		return
	}
	roundStart := time.Now()
	held, err := w.hold(ctx, want)
	if errors.Is(err, errPoolBusy) {
		releaseAll(held)
		return
	}
	if err != nil {
		releaseAll(held)
		w.reportFailure(ctx, err)
		return
	}
	missing := countOpenedSince(held, roundStart)
	broken, aged := w.probe(ctx, held)

	if broken+aged > 0 {
		// 再占一次才会真的新建: 只补一条的话, 拿到的是刚放回去的那条好连接。
		held, err = w.hold(ctx, want)
		releaseAll(held)
		if err != nil && !errors.Is(err, errPoolBusy) {
			w.reportFailure(ctx, err)
			return
		}
	}
	if ctx.Err() != nil {
		return
	}
	w.metrics.addOpened(ctx, reasonMissing, missing)
	w.metrics.addOpened(ctx, reasonBroken, broken)
	w.metrics.addOpened(ctx, reasonAged, aged)
	if broken > 0 {
		slog.InfoContext(ctx, "数据库连接保温: 有连接探活不通, 已换新", "broken", broken)
	}
	if w.failing {
		w.failing = false
		slog.InfoContext(ctx, "数据库连接保温恢复正常")
	}
}

// hold 同时占住 n 条连接, 池里不够就新建。
//
// 必须同时占住: 连接池先给最近用过的那条, 逐条「拿一条、探、放回」会反复拿到同一条。
// 出错时已经拿到的也一并返回, 由调用方放回。
func (w *connWarmer) hold(ctx context.Context, n int) ([]*sql.Conn, error) {
	conns := make([]*sql.Conn, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { conns[i], errs[i] = w.holdOne(ctx) })
	}
	wg.Wait()

	held := conns[:0]
	for _, conn := range conns {
		if conn != nil {
			held = append(held, conn)
		}
	}
	return held, errors.Join(errs...)
}

// errPoolBusy 连接都被请求占着, 排队没等到。连接正在被使用, 不需要保温, 也不是故障。
var errPoolBusy = errors.New("连接池正忙")

// holdOne 拿一条连接 (空闲的或新建的)。时限比 connectLimit 长, 所以连不上时先返回的是建连的错误,
// 等到这个时限才结束的就是在排队。
func (w *connWarmer) holdOne(ctx context.Context) (*sql.Conn, error) {
	waitCtx, cancel := context.WithTimeout(ctx, connectLimit+time.Second)
	defer cancel()
	conn, err := w.db.Conn(waitCtx)
	if err != nil && ctx.Err() == nil && waitCtx.Err() != nil && !errors.Is(err, errConnectTimeout) {
		return nil, errPoolBusy
	}
	return conn, err
}

// probe 逐条探活 (同时进行, 探完一条放回一条), 返回丢掉了几条坏的、几条快到寿命的。
func (w *connWarmer) probe(ctx context.Context, held []*sql.Conn) (broken, aged int) {
	reasons := make([]string, len(held))
	var wg sync.WaitGroup
	for i, conn := range held {
		wg.Go(func() {
			defer func() { _ = conn.Close() }()
			if reasons[i] = w.probeOne(ctx, conn); reasons[i] != "" {
				discard(conn)
			}
		})
	}
	wg.Wait()
	for _, reason := range reasons {
		switch reason {
		case reasonBroken:
			broken++
		case reasonAged:
			aged++
		}
	}
	return broken, aged
}

// probeOne 返回这条连接该丢掉的原因, 空 = 留着。
func (w *connWarmer) probeOne(ctx context.Context, conn *sql.Conn) string {
	if openedAt, ok := openedAtOf(conn); ok && time.Since(openedAt) >= w.cfg.retireAge {
		return reasonAged
	}
	pingCtx, cancel := context.WithTimeout(ctx, w.cfg.pingLimit)
	defer cancel()
	if err := conn.PingContext(pingCtx); err != nil {
		return reasonBroken
	}
	return ""
}

func (w *connWarmer) reportFailure(ctx context.Context, err error) {
	if ctx.Err() != nil { // 正在退出, 不是数据库的问题
		return
	}
	w.metrics.addKeepWarmFailure(ctx)
	if w.failing {
		slog.DebugContext(ctx, "数据库连接保温仍未恢复", "err", err)
		return
	}
	w.failing = true
	slog.WarnContext(ctx, "数据库连接保温失败: 没能凑够热连接, 之后继续按间隔重试, 恢复前不再重复记录",
		"err", err, "interval", w.cfg.interval.String())
}

func releaseAll(conns []*sql.Conn) {
	for _, conn := range conns {
		_ = conn.Close()
	}
}

// discard 让连接池丢掉这条连接 (返回 ErrBadConn 是 database/sql 约定的「这条不要了」)。已经被丢掉的再调无害。
func discard(conn *sql.Conn) {
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
}

func openedAtOf(conn *sql.Conn) (openedAt time.Time, ok bool) {
	_ = conn.Raw(func(dc any) error {
		if pooled, isPooled := dc.(*pooledConn); isPooled {
			openedAt, ok = pooled.openedAt, true
		}
		return nil
	})
	return openedAt, ok
}

func countOpenedSince(conns []*sql.Conn, since time.Time) int {
	n := 0
	for _, conn := range conns {
		if openedAt, ok := openedAtOf(conn); ok && !openedAt.Before(since) {
			n++
		}
	}
	return n
}
