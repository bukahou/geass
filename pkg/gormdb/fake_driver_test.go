package gormdb

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// fakeDSN 只用来解析出地址与库名 (连接走 fakeServer, 不会连它)。
const fakeDSN = "user:password@tcp(db.example:4000)/geass?parseTime=true"

// fakeServer 是测试里的「数据库」: 不走网络, 但连接实现驱动的全部接口, GORM 与 database/sql 走的是完整路径。
// 真实的驱动与协议由 stalled_link_test.go 在真库上测。
//
// 默认行为: SELECT VERSION() 返回版本号, 语句里含 missing_table 的报错, 其余返回空结果。
type fakeServer struct {
	mu    sync.Mutex
	conns []*fakeConn // 建过的所有连接, 按先后

	// 下面几个钩子返回错误 = 这一步失败; nil 钩子 = 正常
	onConnect func(ctx context.Context) error
	onQuery   func(ctx context.Context, c *fakeConn, query string) error
	onExec    func(ctx context.Context, c *fakeConn, query string) error
	onPing    func(ctx context.Context, c *fakeConn) error
}

type fakeConn struct {
	server  *fakeServer
	id      int // 从 1 开始
	mu      sync.Mutex
	closed  bool
	queries []string
	execs   []string
	pings   int
}

func (s *fakeServer) Driver() driver.Driver { return nil }

func (s *fakeServer) Connect(ctx context.Context) (driver.Conn, error) {
	if s.onConnect != nil {
		if err := s.onConnect(ctx); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := &fakeConn{server: s, id: len(s.conns) + 1}
	s.conns = append(s.conns, c)
	return c, nil
}

func (s *fakeServer) all() []*fakeConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*fakeConn(nil), s.conns...)
}

func (s *fakeServer) opened() int { return len(s.all()) }

// alive 还没关的连接。
func (s *fakeServer) alive() []*fakeConn {
	var out []*fakeConn
	for _, c := range s.all() {
		if !c.isClosed() {
			out = append(out, c)
		}
	}
	return out
}

func (c *fakeConn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

func (c *fakeConn) pingCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pings
}

// breaks 模拟驱动的行为: 连接坏了就关掉自己, 之后 IsValid 为假。
func (c *fakeConn) breaks(err error) error {
	if errors.Is(err, mysqldriver.ErrInvalidConn) {
		_ = c.Close()
	}
	return err
}

func (c *fakeConn) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.mu.Lock()
	c.queries = append(c.queries, query)
	c.mu.Unlock()
	if query == "SELECT VERSION()" {
		return &fakeRows{values: []driver.Value{"8.0.11-TiDB-fake"}}, nil
	}
	if c.server.onQuery != nil {
		if err := c.server.onQuery(ctx, c, query); err != nil {
			return nil, c.breaks(err)
		}
	}
	if strings.Contains(query, "missing_table") {
		return nil, errors.New("Error 1146: Table 'geass.missing_table' doesn't exist")
	}
	return &fakeRows{}, nil
}

func (c *fakeConn) ExecContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.mu.Lock()
	c.execs = append(c.execs, query)
	c.mu.Unlock()
	if c.server.onExec != nil {
		if err := c.server.onExec(ctx, c, query); err != nil {
			return nil, c.breaks(err)
		}
	}
	return driver.RowsAffected(1), nil
}

func (c *fakeConn) Ping(ctx context.Context) error {
	c.mu.Lock()
	c.pings++
	c.mu.Unlock()
	if c.server.onPing != nil {
		return c.breaks(c.server.onPing(ctx, c))
	}
	return nil
}

func (c *fakeConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	return nil
}

func (c *fakeConn) ResetSession(context.Context) error {
	if c.isClosed() {
		return driver.ErrBadConn
	}
	return nil
}

func (c *fakeConn) IsValid() bool                                               { return !c.isClosed() }
func (c *fakeConn) CheckNamedValue(*driver.NamedValue) error                    { return nil }
func (c *fakeConn) Prepare(string) (driver.Stmt, error)                         { return nil, errors.New("不支持 Prepare") }
func (c *fakeConn) PrepareContext(context.Context, string) (driver.Stmt, error) { return c.Prepare("") }
func (c *fakeConn) Begin() (driver.Tx, error)                                   { return fakeTx{}, nil }
func (c *fakeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}

type fakeTx struct{}

func (fakeTx) Commit() error   { return nil }
func (fakeTx) Rollback() error { return nil }

// fakeRows 最多一行。
type fakeRows struct{ values []driver.Value }

func (*fakeRows) Columns() []string { return []string{"id"} }
func (*fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dest, r.values)
	r.values = nil
	return nil
}

// openFake 走生产同一条装配路径 (openGormDB), 只把连接器换成 fakeServer。默认不保温。
func openFake(t *testing.T, server *fakeServer, cfg openConfig) *gorm.DB {
	t.Helper()
	dsnConfig, err := mysqldriver.ParseDSN(fakeDSN)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ioLimit == 0 {
		cfg.ioLimit = statementLimit
	}
	db, closeDB, err := openGormDB(&limitedConnector{Connector: server, limit: time.Second}, dsnConfig, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeDB)
	return db
}
