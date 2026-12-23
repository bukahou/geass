package gormdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log/slog"
	"net"
	"runtime"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/utils"
)

// readRetryPool 是 GORM 用的连接池: 读语句因为连接的原因失败时, 换一条新连接重试一次。
//
// 只重试读: 写语句没等到回应时, 服务端可能已经执行过了, 再发一次就可能写两遍。
// 所以 ExecContext 与事务 (BeginTx 返回的 *sql.Tx 不经过这里) 都不重试。
//
// 管不到的一种情况: 已经开始返回结果、读到一半才断开。那时行已经交给调用方, 只能报错。
type readRetryPool struct {
	*sql.DB
	metrics *poolMetrics
	ioLimit time.Duration
}

var (
	_ gorm.ConnPool       = (*readRetryPool)(nil)
	_ gorm.TxBeginner     = (*readRetryPool)(nil)
	_ gorm.GetDBConnector = (*readRetryPool)(nil)
)

// GetDBConn 让 gorm.DB.DB() 拿得到底层的 *sql.DB。
func (p *readRetryPool) GetDBConn() (*sql.DB, error) { return p.DB, nil }

func (p *readRetryPool) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	start := time.Now()
	rows, err := p.queryOnce(ctx, query, args)
	if !shouldRetryRead(ctx, query, err) {
		return rows, err
	}
	// ⚠️ CallerFrame 要在 GORM 直接调到的这个方法里调 (它跳过固定的层数), 与 slogLogger.Trace 同一条约束。
	p.logRetry(ctx, utils.CallerFrame(), query, err, time.Since(start))
	return p.queryOnce(withFreshConn(ctx), query, args)
}

func (p *readRetryPool) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	start := time.Now()
	row := p.queryRowOnce(ctx, query, args)
	if !shouldRetryRead(ctx, query, row.Err()) {
		return row
	}
	p.logRetry(ctx, utils.CallerFrame(), query, row.Err(), time.Since(start))
	return p.queryRowOnce(withFreshConn(ctx), query, args)
}

func (p *readRetryPool) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	ctx, settle := p.metrics.trackWait(ctx)
	defer settle()
	return p.DB.ExecContext(ctx, query, args...)
}

func (p *readRetryPool) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	ctx, settle := p.metrics.trackWait(ctx)
	defer settle()
	return p.DB.BeginTx(ctx, opts)
}

func (p *readRetryPool) queryOnce(ctx context.Context, query string, args []any) (*sql.Rows, error) {
	ctx, settle := p.metrics.trackWait(ctx)
	defer settle()
	return p.DB.QueryContext(ctx, query, args...)
}

func (p *readRetryPool) queryRowOnce(ctx context.Context, query string, args []any) *sql.Row {
	ctx, settle := p.metrics.trackWait(ctx)
	defer settle()
	return p.DB.QueryRowContext(ctx, query, args...)
}

// logRetry 重试留痕, 位置记成业务调用方 (发起这条语句的 repository 那一行)。语句只有占位符, 不带参数值。
func (p *readRetryPool) logRetry(ctx context.Context, caller runtime.Frame, query string, err error, elapsed time.Duration) {
	// 驱动对「等太久」和「被断开」返回同一个错误, 只能按等了多久区分; 只用在日志里, 不影响怎么处理。
	reason := "连接断开"
	if elapsed >= p.ioLimit {
		reason = "超时没有返回"
	}
	logAtCaller(ctx, slog.LevelWarn, caller, "数据库读取失败, 换一条新连接重试一次",
		"reason", reason, "err", err, "elapsed_ms", elapsed.Milliseconds(), "sql", query)
}

// shouldRetryRead 这次失败值不值得换一条连接再读一次。
func shouldRetryRead(ctx context.Context, query string, err error) bool {
	return err != nil &&
		ctx.Err() == nil && // 请求已取消或已超过它自己的时限: 没有人在等结果了
		isConnFailure(err) &&
		isReadStatement(query)
}

// isConnFailure 失败的原因是连接 (断开、超时没返回、连不上), 不是语句本身。
//
// ErrInvalidConn: 连接在读写途中断开, 或超过 readTimeout 没有返回 (驱动不区分这两种)
// ErrBadConn: 连接在发出语句之前就坏了, 且 database/sql 自己换了几条都不行
// errConnectTimeout / net.Error: 建连失败
func isConnFailure(err error) bool {
	var netErr net.Error
	return errors.Is(err, mysqldriver.ErrInvalidConn) ||
		errors.Is(err, driver.ErrBadConn) ||
		errors.Is(err, errConnectTimeout) ||
		errors.As(err, &netErr)
}

// isReadStatement 只认 SELECT 开头的语句 (允许名单): 认不出来的一律当写, 不重试。
//
// GORM 的查询都走 QueryContext, 但 Raw("…").Scan 也能执行带返回值的写语句, 所以不能只看走的是哪个方法。
func isReadStatement(query string) bool {
	const verb = "SELECT"
	query = strings.TrimLeft(query, " \t\r\n(") // UNION 的各段可能带括号
	if len(query) <= len(verb) || !strings.EqualFold(query[:len(verb)], verb) {
		return false
	}
	return strings.ContainsRune(" \t\r\n", rune(query[len(verb)]))
}
