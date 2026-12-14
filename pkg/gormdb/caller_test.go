package gormdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ============ 假驱动: 不连库也能让 GORM 走完整条执行路径 ============

// fakeDriver 的查询: SQL 里含 missing_table 的报错, 其余返回空结果。
type fakeDriver struct{}
type fakeConn struct{}
type emptyRows struct{}

func (fakeDriver) Open(string) (driver.Conn, error) { return fakeConn{}, nil }

func (fakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("不支持 Prepare") }
func (fakeConn) Close() error                        { return nil }
func (fakeConn) Begin() (driver.Tx, error)           { return nil, errors.New("不支持事务") }
func (fakeConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, "missing_table") {
		return nil, errors.New("Error 1146: Table 'geass.missing_table' doesn't exist")
	}
	return emptyRows{}, nil
}

func (emptyRows) Columns() []string         { return []string{"id"} }
func (emptyRows) Close() error              { return nil }
func (emptyRows) Next([]driver.Value) error { return io.EOF }

var registerFakeDriver sync.Once

// openFakeDB 用假驱动开一个 GORM 连接, 日志走本包的 slogLogger (与生产同一个)。
func openFakeDB(t *testing.T, slow time.Duration) *gorm.DB {
	t.Helper()
	registerFakeDriver.Do(func() { sql.Register("gormdb-fake", fakeDriver{}) })
	sqlDB, err := sql.Open("gormdb-fake", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{Logger: newSlogLogger(logger.Warn, slow)})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// recordCapture 留下每条 slog 记录, 供断言级别与位置。
type recordCapture struct {
	mu      sync.Mutex
	records []slog.Record
}

func (c *recordCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c *recordCapture) Handle(_ context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.records = append(c.records, r.Clone())
	return nil
}
func (c *recordCapture) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *recordCapture) WithGroup(string) slog.Handler      { return c }

func captureSlog(t *testing.T) *recordCapture {
	t.Helper()
	c := &recordCapture{}
	prev := slog.Default()
	slog.SetDefault(slog.New(c))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return c
}

// ============ 模拟业务仓储: 位置要指向这里, 而不是 pkg/gormdb 自己 ============

type rowModel struct{ ID int64 }

// findFromMissingTable 模拟一个 repository 方法; 返回发起查询那一行的行号。
func findFromMissingTable(ctx context.Context, db *gorm.DB) (int, error) {
	_, _, line, _ := runtime.Caller(0)
	var rows []rowModel
	return line + 2, db.WithContext(ctx).Table("missing_table").Find(&rows).Error
}

func findFromOKTable(ctx context.Context, db *gorm.DB) (int, error) {
	_, _, line, _ := runtime.Caller(0)
	var rows []rowModel
	return line + 2, db.WithContext(ctx).Table("ok_table").Find(&rows).Error
}

func assertBusinessCaller(t *testing.T, r slog.Record, wantLine int, wantFunc string) {
	t.Helper()
	src := r.Source()
	if src == nil || src.File == "" {
		t.Fatalf("「%s」没有源码位置", r.Message)
	}
	if strings.HasSuffix(src.File, "slog_logger.go") {
		t.Fatalf("「%s」的位置是 pkg/gormdb 自己 (%s:%d), 不是业务调用方", r.Message, src.File, src.Line)
	}
	if !strings.HasSuffix(src.File, "caller_test.go") || src.Line != wantLine || !strings.HasSuffix(src.Function, wantFunc) {
		t.Errorf("「%s」位置 = %s:%d (%s), 期望 caller_test.go:%d (%s)", r.Message, src.File, src.Line, src.Function, wantLine, wantFunc)
	}
}

// ⭐ 「数据库语句出错」的位置是业务调用方 (repository 那一行)。
func TestTrace_语句出错带业务调用方位置(t *testing.T) {
	rec := captureSlog(t)
	db := openFakeDB(t, 0)

	line, err := findFromMissingTable(context.Background(), db)
	if err == nil {
		t.Fatal("假驱动应报错")
	}

	if len(rec.records) != 1 || rec.records[0].Level != slog.LevelWarn {
		t.Fatalf("应记 1 条 WARN, 实际 %d 条", len(rec.records))
	}
	assertBusinessCaller(t, rec.records[0], line, "findFromMissingTable")
}

// 慢查询同理: 位置是业务调用方。
func TestTrace_慢查询带业务调用方位置(t *testing.T) {
	rec := captureSlog(t)
	db := openFakeDB(t, time.Nanosecond)

	line, err := findFromOKTable(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}

	if len(rec.records) != 1 || rec.records[0].Message != "数据库慢查询" {
		t.Fatalf("应记 1 条慢查询, 实际 %d 条", len(rec.records))
	}
	assertBusinessCaller(t, rec.records[0], line, "findFromOKTable")
}

// ⭐ 请求已取消 (客户端断开) 时语句出错不记 WARN —— 那是调用方走了, 不是数据库的问题。
// 判断看 ctx, 不看 err (驱动这时报的是连接已关闭之类)。
func TestTrace_请求取消时不记WARN(t *testing.T) {
	rec := captureSlog(t)
	l := newSlogLogger(logger.Warn, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	l.Trace(ctx, time.Now(), func() (string, int64) { return "SELECT 1", 0 }, errors.New("invalid connection"))

	for _, r := range rec.records {
		if r.Level >= slog.LevelWarn {
			t.Errorf("请求取消后记了 %v: %s", r.Level, r.Message)
		}
	}
	if len(rec.records) != 1 || rec.records[0].Level != slog.LevelDebug {
		t.Errorf("应降为 1 条 DEBUG (留排障线索), 实际 %d 条", len(rec.records))
	}
}

// 超时不是调用方走了, 照常 WARN。
func TestTrace_超时照常WARN(t *testing.T) {
	rec := captureSlog(t)
	l := newSlogLogger(logger.Warn, time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	l.Trace(ctx, time.Now(), func() (string, int64) { return "SELECT 1", 0 }, context.DeadlineExceeded)

	if len(rec.records) != 1 || rec.records[0].Level != slog.LevelWarn {
		t.Errorf("超时应记 1 条 WARN, 实际 %v", rec.records)
	}
}
