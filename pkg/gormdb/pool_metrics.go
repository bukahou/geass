package gormdb

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/semconv/v1.43.0/dbconv"
)

// poolMeterName 是连接池指标的 instrumentation scope。
const poolMeterName = "github.com/bukahou/geass/pkg/gormdb"

// 保温指标: 语义约定里没有这类指标, 用本项目自己的名字。
const (
	keepWarmOpenedName = "geass.db.keep_warm.opened"
	keepWarmFailedName = "geass.db.keep_warm.failed"
	keepWarmReasonAttr = attribute.Key("geass.db.keep_warm.reason")
)

// poolMetrics 是一个连接池的指标。
//
// 按 OTel 语义约定 db.client.connection.* (Go 的 database/sql 没有官方埋点, 平台按这些名字与属性认;
// 名字、单位、仪表类型都取自 semconv 生成的 dbconv, 不手写字符串):
//   - count             在用 / 空闲 (state = used / idle)
//   - max / idle.max    上限 / 空闲上限
//   - pending_requests  此刻有多少条语句在等连接 (排队, 或等新连接建好)
//   - wait_time         每条语句等了多久才拿到连接; 池里有空闲连接时接近 0
//
// 保温 (keep_warm.go):
//   - geass.db.keep_warm.opened  保温新开了几条连接, 按原因: missing = 池里不够, broken = 探活不通, aged = 快到寿命
//   - geass.db.keep_warm.failed  有几轮没能凑够热连接 (连不上库)
//
// nil 可用 (没开指标): 所有方法什么都不做。
type poolMetrics struct {
	pool     attribute.KeyValue
	pending  atomic.Int64
	waitTime dbconv.ClientConnectionWaitTime
	poolName string
	opened   metric.Int64Counter
	failed   metric.Int64Counter
}

// registerPoolMetrics 建好所有仪表并注册采集回调。
// 注册失败时返回 nil 与错误; mp 是 no-op (没开 metrics) 时, 回调永远不会被调用。
func registerPoolMetrics(mp metric.MeterProvider, sqlDB *sql.DB, poolName string, idleMax int) (*poolMetrics, error) {
	meter := mp.Meter(poolMeterName)
	m := &poolMetrics{pool: semconv.DBClientConnectionPoolName(poolName), poolName: poolName}
	if err := m.observePoolState(meter, sqlDB, idleMax); err != nil {
		return nil, err
	}
	var err error
	// 边界按秒给: SDK 的默认边界是按毫秒设计的, 用在秒上全部落进第一格。
	m.waitTime, err = dbconv.NewClientConnectionWaitTime(meter,
		metric.WithExplicitBucketBoundaries(0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10))
	if err != nil {
		return nil, fmt.Errorf("创建等待连接耗时指标失败: %w", err)
	}
	m.opened, err = meter.Int64Counter(keepWarmOpenedName,
		metric.WithUnit("{connection}"), metric.WithDescription("保温新开的连接数"))
	if err != nil {
		return nil, fmt.Errorf("创建保温建连指标失败: %w", err)
	}
	m.failed, err = meter.Int64Counter(keepWarmFailedName,
		metric.WithUnit("{round}"), metric.WithDescription("没能凑够热连接的保温轮数"))
	if err != nil {
		return nil, fmt.Errorf("创建保温失败指标失败: %w", err)
	}
	return m, nil
}

// observePoolState 注册按采集周期读一次的那几项 (来自 sqlDB.Stats() 与排队计数)。
func (m *poolMetrics) observePoolState(meter metric.Meter, sqlDB *sql.DB, idleMax int) error {
	count, err := dbconv.NewClientConnectionCountObservable(meter)
	if err != nil {
		return fmt.Errorf("创建连接数指标失败: %w", err)
	}
	maxConns, err := dbconv.NewClientConnectionMaxObservable(meter)
	if err != nil {
		return fmt.Errorf("创建连接上限指标失败: %w", err)
	}
	idleMaxConns, err := dbconv.NewClientConnectionIdleMaxObservable(meter)
	if err != nil {
		return fmt.Errorf("创建空闲上限指标失败: %w", err)
	}
	pending, err := dbconv.NewClientConnectionPendingRequestsObservable(meter)
	if err != nil {
		return fmt.Errorf("创建排队数指标失败: %w", err)
	}

	usedAttrs := metric.WithAttributes(m.pool, count.AttrClientConnectionState(dbconv.ClientConnectionStateUsed))
	idleAttrs := metric.WithAttributes(m.pool, count.AttrClientConnectionState(dbconv.ClientConnectionStateIdle))
	poolAttrs := metric.WithAttributes(m.pool)

	_, err = meter.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		stats := sqlDB.Stats()
		o.ObserveInt64(count.Inst(), int64(stats.InUse), usedAttrs)
		o.ObserveInt64(count.Inst(), int64(stats.Idle), idleAttrs)
		o.ObserveInt64(maxConns.Inst(), int64(stats.MaxOpenConnections), poolAttrs)
		o.ObserveInt64(idleMaxConns.Inst(), int64(idleMax), poolAttrs)
		o.ObserveInt64(pending.Inst(), m.pending.Load(), poolAttrs)
		return nil
	}, count.Inst(), maxConns.Inst(), idleMaxConns.Inst(), pending.Inst())
	if err != nil {
		return fmt.Errorf("注册连接池指标回调失败: %w", err)
	}
	return nil
}

// ============ 等连接 ============

// waitTicket 跟着 ctx 从连接池入口走到驱动的连接: database/sql 不说什么时候把连接交到手,
// 但拿到连接后会用同一个 ctx 调驱动, 那一刻就是等到了 (见 pooledConn)。
type waitTicket struct {
	metrics *poolMetrics
	start   time.Time
	once    sync.Once
}

type waitTicketKey struct{}

// trackWait 开始等一条连接。返回的函数必须在这次调用结束时执行:
// 没等到就结束的 (取消、连不上) 从排队数里去掉, 不记耗时。
func (m *poolMetrics) trackWait(ctx context.Context) (context.Context, func()) {
	if m == nil {
		return ctx, func() {}
	}
	t := &waitTicket{metrics: m, start: time.Now()}
	m.pending.Add(1)
	return context.WithValue(ctx, waitTicketKey{}, t), func() {
		t.once.Do(func() { m.pending.Add(-1) })
	}
}

// markConnAcquired 由 pooledConn 在开始用连接时调用; ctx 里没有 ticket (事务里的语句、没开指标) 时什么都不做。
func markConnAcquired(ctx context.Context) {
	t, ok := ctx.Value(waitTicketKey{}).(*waitTicket)
	if !ok {
		return
	}
	t.once.Do(func() {
		t.metrics.pending.Add(-1)
		t.metrics.waitTime.Record(ctx, time.Since(t.start).Seconds(), t.metrics.poolName)
	})
}

// ============ 保温 ============

func (m *poolMetrics) addOpened(ctx context.Context, reason string, n int) {
	if m == nil || n <= 0 {
		return
	}
	m.opened.Add(ctx, int64(n), metric.WithAttributes(m.pool, keepWarmReasonAttr.String(reason)))
}

func (m *poolMetrics) addKeepWarmFailure(ctx context.Context) {
	if m == nil {
		return
	}
	m.failed.Add(ctx, 1, metric.WithAttributes(m.pool))
}
