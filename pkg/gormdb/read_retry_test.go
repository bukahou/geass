package gormdb

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

const retryMessage = "数据库读取失败, 换一条新连接重试一次"

// breakOnConn 让第 id 条连接上的业务查询报连接断开。
func breakOnConn(ids ...int) func(context.Context, *fakeConn, string) error {
	return func(_ context.Context, c *fakeConn, _ string) error {
		for _, id := range ids {
			if c.id == id {
				return mysqldriver.ErrInvalidConn
			}
		}
		return nil
	}
}

func recordsOf(rec *recordCapture, msg string) []slog.Record {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var out []slog.Record
	for _, r := range rec.records {
		if r.Message == msg {
			out = append(out, r)
		}
	}
	return out
}

func rowFromOKTable(ctx context.Context, db *gorm.DB) (line int, err error) {
	_, _, line, _ = runtime.Caller(0)
	row := db.WithContext(ctx).Raw("SELECT id FROM ok_table WHERE name = ?", paramSentinel).Row()
	return line + 1, row.Err()
}

func scanFromOKTable(ctx context.Context, db *gorm.DB) (line int, err error) {
	var rows []rowModel
	_, _, line, _ = runtime.Caller(0)
	return line + 1, db.WithContext(ctx).Raw("SELECT\n\tid FROM ok_table WHERE name = ?", paramSentinel).Scan(&rows).Error
}

// ⭐ 读到一半连接断开: 换一条新连接重试一次并成功; 留一条 WARN, 位置是业务调用方, 不带参数值。
func TestReadRetry_连接断开后换连接重试成功(t *testing.T) {
	reads := map[string]func(context.Context, *gorm.DB) (int, error){
		"findFromOKTable": findFromOKTable, // GORM 拼的查询
		"scanFromOKTable": scanFromOKTable, // 手写 SQL 取多行
		"rowFromOKTable":  rowFromOKTable,  // 手写 SQL 取一行
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			server := &fakeServer{onQuery: breakOnConn(1)}
			db := openFake(t, server, openConfig{})
			rec := captureSlog(t)

			line, err := read(context.Background(), db)
			if err != nil {
				t.Fatalf("应重试成功, 实际 %v", err)
			}
			if got := server.opened(); got != 2 {
				t.Errorf("共建了 %d 条连接, 期望 2 (坏的一条 + 重试的一条)", got)
			}
			warns := recordsOf(rec, retryMessage)
			if len(warns) != 1 || warns[0].Level != slog.LevelWarn {
				t.Fatalf("应有 1 条重试 WARN, 实际 %d 条", len(warns))
			}
			assertCaller(t, warns[0], name, line)
			if sql := sqlAttr(t, warns[0]); strings.Contains(sql, paramSentinel) || !strings.Contains(sql, "SELECT") {
				t.Errorf("WARN 里的语句应只有占位符, 实际 %s", sql)
			}
		})
	}
}

func assertCaller(t *testing.T, r slog.Record, wantFunc string, wantLine int) {
	t.Helper()
	src := r.Source()
	if src == nil || !strings.HasSuffix(src.Function, wantFunc) || src.Line != wantLine {
		t.Errorf("WARN 的位置 = %+v, 期望业务调用方 %s 第 %d 行", src, wantFunc, wantLine)
	}
}

// 只重试一次: 第二次还坏就把错误交给调用方。
func TestReadRetry_只重试一次(t *testing.T) {
	server := &fakeServer{onQuery: func(context.Context, *fakeConn, string) error { return mysqldriver.ErrInvalidConn }}
	db := openFake(t, server, openConfig{})
	rec := captureSlog(t)

	_, err := findFromOKTable(context.Background(), db)
	if !errors.Is(err, mysqldriver.ErrInvalidConn) {
		t.Fatalf("应返回连接断开, 实际 %v", err)
	}
	if got := businessQueries(server); got != 2 {
		t.Errorf("一共发了 %d 次, 期望 2 (原来一次 + 重试一次)", got)
	}
	if n := len(recordsOf(rec, retryMessage)); n != 1 {
		t.Errorf("重试 WARN %d 条, 期望 1", n)
	}
}

func businessQueries(server *fakeServer) int {
	n := 0
	for _, c := range server.all() {
		c.mu.Lock()
		for _, q := range c.queries {
			if q != "SELECT VERSION()" {
				n++
			}
		}
		c.mu.Unlock()
	}
	return n
}

// ⭐ 重试一定用新建的连接: 池里其他闲着的可能是同一个原因坏的, 不拿来冒险。
func TestReadRetry_不用池里其他闲着的连接(t *testing.T) {
	server := &fakeServer{}
	db := openFake(t, server, openConfig{})
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	var held []interface{ Close() error } // 同时占住 3 条再放回, 池里就有 3 条闲着的
	for range 3 {
		conn, err := pool.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, conn)
	}
	for _, conn := range held {
		_ = conn.Close()
	}
	server.onQuery = breakOnConn(1, 2, 3)
	if _, err := findFromOKTable(context.Background(), db); err != nil {
		t.Fatalf("重试应落在新建的连接上并成功, 实际 %v", err)
	}
	if got := server.opened(); got != 4 {
		t.Errorf("共建了 %d 条连接, 期望 4 (闲着的 3 条 + 重试新建的 1 条)", got)
	}
}

// ⭐ 写、事务里的语句、经 Raw 执行的写: 都不重试。
func TestReadRetry_写和事务不重试(t *testing.T) {
	broken := func(context.Context, *fakeConn, string) error { return mysqldriver.ErrInvalidConn }
	cases := map[string]func(*gorm.DB) error{
		"Exec":   func(db *gorm.DB) error { return db.Exec("UPDATE ok_table SET id = 1").Error },
		"Create": func(db *gorm.DB) error { return db.Table("ok_table").Create(&rowModel{ID: 1}).Error },
		"事务里的读": func(db *gorm.DB) error {
			return db.Transaction(func(tx *gorm.DB) error {
				var rows []rowModel
				return tx.Table("ok_table").Find(&rows).Error
			})
		},
		"Raw 执行的写": func(db *gorm.DB) error {
			var rows []rowModel
			return db.Raw("INSERT INTO ok_table (id) VALUES (1) RETURNING id").Scan(&rows).Error
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			server := &fakeServer{onQuery: broken, onExec: broken}
			db := openFake(t, server, openConfig{})
			rec := captureSlog(t)
			if err := run(db); !errors.Is(err, mysqldriver.ErrInvalidConn) {
				t.Fatalf("应把连接断开交给调用方, 实际 %v", err)
			}
			sent := businessQueries(server)
			for _, c := range server.all() {
				sent += len(c.execs)
			}
			if sent != 1 {
				t.Errorf("语句发了 %d 次, 期望 1", sent)
			}
			if n := len(recordsOf(rec, retryMessage)); n != 0 {
				t.Errorf("不该有重试, 实际记了 %d 条", n)
			}
		})
	}
}

// 请求已取消或已超过自己的时限: 没有人在等结果, 不重试。语句本身的错误也不重试。
func TestReadRetry_不该重试的失败(t *testing.T) {
	t.Run("请求取消", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		server := &fakeServer{onQuery: func(context.Context, *fakeConn, string) error {
			cancel()
			return mysqldriver.ErrInvalidConn
		}}
		db := openFake(t, server, openConfig{})
		rec := captureSlog(t)
		if _, err := findFromOKTable(ctx, db); err == nil {
			t.Fatal("应失败")
		}
		if businessQueries(server) != 1 || len(recordsOf(rec, retryMessage)) != 0 {
			t.Error("请求取消后不该重试")
		}
	})
	t.Run("语句本身出错", func(t *testing.T) {
		server := &fakeServer{}
		db := openFake(t, server, openConfig{})
		if _, err := findFromMissingTable(context.Background(), db); err == nil {
			t.Fatal("应失败")
		}
		if got := businessQueries(server); got != 1 {
			t.Errorf("语句发了 %d 次, 期望 1", got)
		}
	})
}

func TestIsConnFailure(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{mysqldriver.ErrInvalidConn, true},
		{fmt.Errorf("包了一层: %w", mysqldriver.ErrInvalidConn), true},
		{driver.ErrBadConn, true},
		{fmt.Errorf("%w (3s): %w", errConnectTimeout, context.DeadlineExceeded), true},
		{&net.OpError{Op: "dial", Err: errors.New("connection refused")}, true},
		{&mysqldriver.MySQLError{Number: 1146, Message: "Table doesn't exist"}, false},
		{context.Canceled, false},
		{gorm.ErrRecordNotFound, false},
	}
	for _, c := range cases {
		if got := isConnFailure(c.err); got != c.want {
			t.Errorf("isConnFailure(%v) = %v, 期望 %v", c.err, got, c.want)
		}
	}
}

func TestIsReadStatement(t *testing.T) {
	cases := map[string]bool{
		"SELECT * FROM a":                    true,
		"select 1":                           true,
		"\n\tSELECT\n\t\ta.* FROM a":         true,
		"(SELECT 1) UNION ALL (SELECT 2)":    true,
		"INSERT INTO a SELECT * FROM b":      false,
		"UPDATE a SET b = (SELECT 1)":        false,
		"DELETE FROM a":                      false,
		"WITH x AS (SELECT 1) DELETE FROM a": false,
		"SELECTED":                           false,
		"SELECT":                             false,
		"":                                   false,
		"/* 注释 */ DELETE FROM a /* SELECT 1 */": false,
	}
	for query, want := range cases {
		if got := isReadStatement(query); got != want {
			t.Errorf("isReadStatement(%q) = %v, 期望 %v", query, got, want)
		}
	}
}

// 建连有自己的时限: 卡在握手上时按时返回, 错误能认出是建连超时; 调用方自己取消时原样返回。
func TestConnect_建连时限(t *testing.T) {
	stuck := &fakeServer{onConnect: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }}
	connector := &limitedConnector{Connector: stuck, limit: 30 * time.Millisecond}

	start := time.Now()
	_, err := connector.Connect(context.Background())
	if !errors.Is(err, errConnectTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("应是建连超时, 实际 %v", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("等了 %v, 时限没起作用", took)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := connector.Connect(ctx); !errors.Is(err, context.Canceled) || errors.Is(err, errConnectTimeout) {
		t.Errorf("调用方取消应原样返回, 实际 %v", err)
	}
}

// 时限写进驱动配置; DSN 里已经写了的不覆盖。
func TestNewMySQLConnector_时限(t *testing.T) {
	for dsn, want := range map[string]time.Duration{
		"u:p@tcp(db.example:4000)/geass":                 7 * time.Second,
		"u:p@tcp(db.example:4000)/geass?readTimeout=20s": 20 * time.Second,
	} {
		cfg, err := mysqldriver.ParseDSN(dsn)
		if err != nil {
			t.Fatal(err)
		}
		if got := withIOLimit(cfg, 7*time.Second); got.ReadTimeout != want || got.WriteTimeout != 7*time.Second {
			t.Errorf("%s: 读 %v 写 %v, 期望读 %v 写 7s", dsn, got.ReadTimeout, got.WriteTimeout, want)
		}
		if cfg.ReadTimeout == 7*time.Second {
			t.Error("不该改传进来的配置")
		}
	}
}
