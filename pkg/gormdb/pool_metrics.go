package gormdb

import (
	"context"
	"database/sql"
	"fmt"

	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/semconv/v1.43.0/dbconv"
)

// poolMeterName 是连接池指标的 instrumentation scope。
const poolMeterName = "github.com/bukahou/geass/pkg/gormdb"

// registerPoolMetrics 按 OTel 语义约定 db.client.connection.* 上报连接池状态。
//
// Go 的 database/sql 没有官方埋点, 按约定名自己报 (平台按这些名字与属性认)。
// 名字、单位、仪表类型 (UpDownCounter) 都取自 semconv 生成的 dbconv, 不手写字符串。
//
// 报三项, 每次采集时从 sqlDB.Stats() 读:
//   - db.client.connection.count     在用 / 空闲 (db.client.connection.state = used / idle)
//   - db.client.connection.max       上限 (SetMaxOpenConns)
//   - db.client.connection.idle.max  空闲上限 (SetMaxIdleConns; Stats 里没有, 用配置值)
//
// ⛔ 不报 pending_requests / wait_time: Stats 只有「累计等过几次、累计等了多久」,
// 没有「此刻排队数」也没有每次等待的分布, 凑出来的数不是约定里的含义。占满看 count(used) 与 max。
//
// mp 是 no-op (没开 metrics) 时, 回调永远不会被调用, 零开销。
func registerPoolMetrics(mp metric.MeterProvider, sqlDB *sql.DB, poolName string, idleMax int) error {
	meter := mp.Meter(poolMeterName)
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

	pool := semconv.DBClientConnectionPoolName(poolName)
	usedAttrs := metric.WithAttributes(pool, count.AttrClientConnectionState(dbconv.ClientConnectionStateUsed))
	idleAttrs := metric.WithAttributes(pool, count.AttrClientConnectionState(dbconv.ClientConnectionStateIdle))
	poolAttrs := metric.WithAttributes(pool)

	_, err = meter.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		stats := sqlDB.Stats()
		o.ObserveInt64(count.Inst(), int64(stats.InUse), usedAttrs)
		o.ObserveInt64(count.Inst(), int64(stats.Idle), idleAttrs)
		o.ObserveInt64(maxConns.Inst(), int64(stats.MaxOpenConnections), poolAttrs)
		o.ObserveInt64(idleMaxConns.Inst(), int64(idleMax), poolAttrs)
		return nil
	}, count.Inst(), maxConns.Inst(), idleMaxConns.Inst())
	if err != nil {
		return fmt.Errorf("注册连接池指标回调失败: %w", err)
	}
	return nil
}
