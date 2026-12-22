package gormdb

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
)

const (
	// connectLimit 建一条连接最多等多久: 拨号 + TLS + 认证 + 会话参数, 整段算在一起。
	connectLimit = 3 * time.Second

	// statementLimit 发出一条语句后, 最多等多久没有任何返回。
	//
	// 用驱动的 readTimeout, 不用「给每条查询设 ctx 时限」:
	//   - 从拿到连接、把语句发出去开始算, 在连接池里排队的时间不算进去 (ctx 时限会把排队也算上,
	//     连接池一忙就把本来正常的查询也判成超时)
	//   - 提交和回滚也管得到 —— database/sql 的 Commit / Rollback 不接受 ctx, 卡住时没有别的手段能让它返回
	//
	// 触发后驱动关掉这条连接并返回 mysql.ErrInvalidConn (与「连接断开」是同一个错误, 见 read_retry.go);
	// 写语句遇到它时, 服务端有没有执行是不确定的。
	//
	// ⚠️ 它对这个进程的所有语句一刀切: 要加正常情况下就会超过它的语句 (大报表、大批量删除), 先另开一个池。
	statementLimit = 3 * time.Second
)

// errConnectTimeout 超过 connectLimit 还没连上 (与「在连接池里排队等太久」区分开)。
var errConnectTimeout = errors.New("在时限内没有连上数据库")

// newMySQLConnector 按解析好的 DSN 造连接器, 并补上建连与读写的时限 (DSN 里写了的以 DSN 为准)。
func newMySQLConnector(dsnConfig *mysqldriver.Config, ioLimit time.Duration) (driver.Connector, error) {
	inner, err := mysqldriver.NewConnector(withIOLimit(dsnConfig, ioLimit))
	if err != nil {
		return nil, fmt.Errorf("数据库连接配置无效: %w", err)
	}
	return &limitedConnector{Connector: inner, limit: connectLimit}, nil
}

func withIOLimit(dsnConfig *mysqldriver.Config, limit time.Duration) *mysqldriver.Config {
	cfg := dsnConfig.Clone()
	if cfg.ReadTimeout == 0 {
		cfg.ReadTimeout = limit
	}
	if cfg.WriteTimeout == 0 {
		cfg.WriteTimeout = limit
	}
	return cfg
}

// limitedConnector 给每次建连加时限, 并把连接包成 pooledConn。
//
// 时限不能只靠调用方的 ctx: 连接池有自己的后台建连 (有人排队且有连接坏掉时), 它用的 ctx 没有截止时间。
type limitedConnector struct {
	driver.Connector
	limit time.Duration
}

func (c *limitedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	connectCtx, cancel := context.WithTimeout(ctx, c.limit)
	defer cancel()
	conn, err := c.Connector.Connect(connectCtx)
	if err != nil {
		if ctx.Err() == nil && connectCtx.Err() != nil {
			return nil, fmt.Errorf("%w (%s): %w", errConnectTimeout, c.limit, connectCtx.Err())
		}
		return nil, err
	}
	full, ok := conn.(driverConn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("数据库驱动的连接缺少必需的接口 (驱动版本变了?)")
	}
	return &pooledConn{driverConn: full, openedAt: time.Now()}, nil
}

// driverConn 是 go-sql-driver 的连接实现的全部可选接口。
// 包装时必须一个不少地转发: 少了哪个, database/sql 会静默退回到较弱的做法 (不带 ctx、不检查连接死活)。
type driverConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.NamedValueChecker
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

// pooledConn 在驱动的连接上多记一件事: 什么时候建的。其余全部转发。
//
// 用处有三: 重试时要新连接 (ResetSession); 保温在到期之前换掉旧的 (keep_warm.go); 记「等了多久才拿到连接」。
type pooledConn struct {
	driverConn
	openedAt time.Time
}

// ResetSession 由 database/sql 在从池里取出一条用过的连接时调用, 返回 ErrBadConn = 这条不要, 换一条。
func (c *pooledConn) ResetSession(ctx context.Context) error {
	if notBefore, ok := ctx.Value(freshConnKey{}).(time.Time); ok && c.openedAt.Before(notBefore) {
		return driver.ErrBadConn
	}
	return c.driverConn.ResetSession(ctx)
}

func (c *pooledConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	markConnAcquired(ctx)
	return c.driverConn.QueryContext(ctx, query, args)
}

func (c *pooledConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	markConnAcquired(ctx)
	return c.driverConn.ExecContext(ctx, query, args)
}

func (c *pooledConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	markConnAcquired(ctx)
	return c.driverConn.BeginTx(ctx, opts)
}

type freshConnKey struct{}

// withFreshConn 让这个 ctx 上的语句只用此刻之后新建的连接: 池里的旧连接会被丢掉。
//
// 重试时用: 刚有一条连接读不到东西, 池里其他闲着的连接可能是同一个原因坏的 (例如链路上的状态丢了),
// 而这种坏法在发语句之前看不出来。
func withFreshConn(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshConnKey{}, time.Now())
}
