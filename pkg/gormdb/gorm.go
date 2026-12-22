// Package gormdb 是跨服务共享的 DB 连接初始化 (GORM + MySQL/TiDB)。
//
// 所有连库的服务共用同一份配置:
//   - 建连与单次读写的时限 (见 connector.go)
//   - 读失败换连接重试一次, 写不重试 (见 read_retry.go)
//   - 常备几条热连接, 定期探活 (见 keep_warm.go)
//   - 连接池参数 (见 pool_limits.go)
//   - 日志统一经 slog (见 slog_logger.go): 进采集端、带 TraceId, 「没查到」不记
package gormdb

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"log/slog"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	geassotel "github.com/bukahou/geass/pkg/otel"
)

// NewGormDB 初始化 GORM MySQL/TiDB 连接、配置连接池并开始保温。
//
// dsn 格式: "user:password@tcp(host:port)/dbname?charset=utf8mb4&parseTime=True&loc=Local"
// TiDB Cloud 需带 ?tls=true (或 ?tls=preferred), 详见 TiDB Cloud connection string 文档。
//
// 返回的关停函数停下保温协程并关掉连接池, 进程退出前必须调用 (在 OTel 关停之前)。
//
// 启动时连不上库直接返回错误 (由调用方退出进程); 启动之后连不上由各次请求报错, 保温只留痕。
//
// Logger: 经 slog 记 slow query 与语句出错 (WARN), 忽略"找不到记录" (业务正常场景, 不是错误)。
//
// 遥测 (见 telemetry.go):
//   - GEASS_OTEL_INSTRUMENT 含 db 时, 每条语句一段 client span (只留占位符, 不带参数值)
//   - 连接池指标总是注册在全局 MeterProvider 上; 名单不含 metrics 时它是 no-op, 不上报
func NewGormDB(dsn string, opts ...Option) (*gorm.DB, func(), error) {
	dsnConfig, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("解析数据库连接串失败: %w", err)
	}
	cfg := openConfig{
		meterProvider: otel.GetMeterProvider(),
		ioLimit:       statementLimit,
		keepWarm:      true,
	}
	if geassotel.InstrumentationEnabled(geassotel.InstrumentDB) {
		cfg.tracerProvider = otel.GetTracerProvider()
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	connector, err := newMySQLConnector(dsnConfig, cfg.ioLimit)
	if err != nil {
		return nil, nil, err
	}
	return openGormDB(connector, dsnConfig, cfg)
}

// Option 改 NewGormDB 的默认行为。
type Option func(*openConfig)

// ForTests 给落库测试用: 不保温 (每个测试各开一个池), 单次读写放宽到 limit (测试里要建库建表)。
func ForTests(limit time.Duration) Option {
	return func(cfg *openConfig) {
		cfg.keepWarm = false
		cfg.ioLimit = limit
	}
}

// openConfig 是 NewGormDB 按环境决定的设置 (本包的测试直接构造, 换成内存导出器)。
type openConfig struct {
	// tracerProvider 非 nil 时给每条语句开一段 client span; nil = 不开
	tracerProvider trace.TracerProvider
	// meterProvider 连接池指标注册在这里; nil = 不注册
	meterProvider metric.MeterProvider
	// ioLimit 单次读写的时限 (见 newMySQLConnector)
	ioLimit time.Duration
	// keepWarm 是否常备热连接 (见 keep_warm.go)
	keepWarm bool
}

func openGormDB(connector driver.Connector, dsnConfig *mysqldriver.Config, cfg openConfig) (*gorm.DB, func(), error) {
	maxOpen := maxOpenConns()
	maxIdle := min(defaultMaxIdleConns, maxOpen)
	target := dbTargetOf(dsnConfig)

	sqlDB := sql.OpenDB(connector)
	sqlDB.SetMaxOpenConns(maxOpen)
	// ⚠️ idle 不得超过 open —— database/sql 会静默把 idle 压到 open,
	// 于是"配了 idle=10 实际生效 5"这件事没有任何症状。显式钳一下并说明。
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxIdleTime(connMaxIdleTime)
	sqlDB.SetConnMaxLifetime(connMaxLifetime)

	var metrics *poolMetrics
	if cfg.meterProvider != nil {
		var err error
		metrics, err = registerPoolMetrics(cfg.meterProvider, sqlDB, target.poolName(), maxIdle)
		if err != nil {
			// 指标是可观测性, 注册失败只降级、不拦启动; 但要留痕 (否则「没有连接池曲线」无从查起)。
			slog.Warn("连接池指标注册失败, 不上报连接池指标", "err", err)
		}
	}

	db, err := gorm.Open(
		mysql.New(mysql.Config{DSNConfig: dsnConfig, Conn: &readRetryPool{DB: sqlDB, metrics: metrics, ioLimit: cfg.ioLimit}}),
		&gorm.Config{
			// 日志接到 slog 默认 logger (进采集端、带 TraceId); 慢查询门槛 1 秒, 「没查到」不记。
			Logger: newSlogLogger(logger.Warn, time.Second),
			// TranslateError 把驱动特定的错误翻译成 GORM 的哨兵错误
			// (1062 → gorm.ErrDuplicatedKey 等), 让业务层能用 errors.Is 判断。
			//
			// 不开的话只有两条路: 要么 import go-sql-driver 去匹配错误码 (业务层
			// 就此绑死驱动), 要么解析错误字符串 (随 MySQL/TiDB 版本漂移)。
			TranslateError: true,
		})
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}
	if cfg.tracerProvider != nil {
		if err := db.Use(newTracingPlugin(cfg.tracerProvider, target)); err != nil {
			_ = sqlDB.Close()
			return nil, nil, fmt.Errorf("装配数据库链路埋点失败: %w", err)
		}
	}

	stopKeepWarm := func() {}
	if cfg.keepWarm {
		stopKeepWarm = startKeepWarm(sqlDB, keepWarmConfigFor(maxOpen), metrics)
	}
	return db, func() {
		stopKeepWarm()
		if err := sqlDB.Close(); err != nil {
			slog.Warn("关闭数据库连接池失败", "err", err)
		}
	}, nil
}
