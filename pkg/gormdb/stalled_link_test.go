package gormdb_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/gormdb"
)

// 真驱动 + 真库, 中间隔一个能卡住、能掐断的转发器: 验的是驱动在这些情况下真实的表现
// (关不关连接、报什么错), 假驱动验不出来。

const (
	testIOLimit = 300 * time.Millisecond
	probeTable  = "gormdb_link_probe"
)

// link 是测试库前面的 TCP 转发器。
type link struct {
	listener net.Listener
	target   string
	accepted atomic.Int64
	mu       sync.Mutex
	conns    []*linkConn
}

type linkConn struct {
	client, server net.Conn
	stalled        atomic.Bool // 服务端的回应不再转给客户端 (请求照常送到)
	cutOnRequest   atomic.Bool // 客户端下一次发来数据时掐断
}

func newLink(t *testing.T, target string) *link {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &link{listener: listener, target: target}
	go l.serve()
	t.Cleanup(func() {
		_ = listener.Close()
		l.each(func(c *linkConn) { c.cut() })
	})
	return l
}

func (l *link) serve() {
	for {
		client, err := l.listener.Accept()
		if err != nil {
			return
		}
		server, err := net.Dial("tcp", l.target)
		if err != nil {
			_ = client.Close()
			continue
		}
		c := &linkConn{client: client, server: server}
		l.mu.Lock()
		l.conns = append(l.conns, c)
		l.mu.Unlock()
		l.accepted.Add(1)
		go c.forward(client, server, func() bool { return !c.cutOnRequest.Load() })
		go c.forward(server, client, func() bool { return !c.stalled.Load() })
	}
}

// forward 转发一个方向; pass 为假时: 卡住 = 读走但不转, 掐断 = 关掉两端。
func (c *linkConn) forward(from, to net.Conn, pass func() bool) {
	defer c.cut()
	buf := make([]byte, 32<<10)
	for {
		n, err := from.Read(buf)
		if err != nil {
			return
		}
		if !pass() {
			if c.cutOnRequest.Load() {
				return
			}
			continue
		}
		if _, err := to.Write(buf[:n]); err != nil {
			return
		}
	}
}

func (c *linkConn) cut() {
	_ = c.client.Close()
	_ = c.server.Close()
}

// each 对此刻已有的连接做一件事 (之后新建的不受影响)。
func (l *link) each(do func(*linkConn)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range l.conns {
		do(c)
	}
}

// openLinked 经转发器连测试库, 并准备一张自己的表。
func openLinked(t *testing.T, warmInterval time.Duration) (*gorm.DB, *link) {
	t.Helper()
	dsnConfig, err := mysqldriver.ParseDSN(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	direct := testdb.Open(t)
	for _, q := range []string{
		"DROP TABLE IF EXISTS " + probeTable,
		"CREATE TABLE " + probeTable + " (id BIGINT PRIMARY KEY AUTO_INCREMENT, n INT NOT NULL)",
		"INSERT INTO " + probeTable + " (n) VALUES (1), (2), (3)",
	} {
		if err := direct.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { direct.Exec("DROP TABLE IF EXISTS " + probeTable) })

	l := newLink(t, dsnConfig.Addr)
	dsnConfig.Addr = l.listener.Addr().String()
	db, closeDB, err := gormdb.OpenWithLimits(dsnConfig.FormatDSN(), testIOLimit, warmInterval)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeDB)
	return db, l
}

func countRows(ctx context.Context, db *gorm.DB) (int64, error) {
	var n int64
	err := db.WithContext(ctx).Table(probeTable).Where("n > ?", 0).Count(&n).Error
	return n, err
}

func mustCount(t *testing.T, db *gorm.DB, want int64) {
	t.Helper()
	n, err := countRows(context.Background(), db)
	if err != nil || n != want {
		t.Fatalf("行数 = %d (%v), 期望 %d", n, err, want)
	}
}

// ⭐ 读卡住 (请求送到了、回应回不来): 到时限返回, 换新连接重试成功。
func TestStalledLink_读卡住后重试成功(t *testing.T) {
	db, l := openLinked(t, 0)
	mustCount(t, db, 3)
	l.each(func(c *linkConn) { c.stalled.Store(true) })

	start := time.Now()
	mustCount(t, db, 3)
	if took := time.Since(start); took < testIOLimit || took > 5*testIOLimit {
		t.Errorf("用了 %v, 应在一个时限 (%v) 多一点", took, testIOLimit)
	}
}

// ⭐ 写卡住: 到时限报错, 不重试 —— 服务端其实收到并执行了, 再发一次就写两遍。
func TestStalledLink_写卡住不重试(t *testing.T) {
	db, l := openLinked(t, 0)
	mustCount(t, db, 3)
	// 不经默认事务, 只发这一条语句: 要看的是「语句送到了、回应回不来」
	db = db.Session(&gorm.Session{SkipDefaultTransaction: true})
	l.each(func(c *linkConn) { c.stalled.Store(true) })

	start := time.Now()
	err := db.Exec("INSERT INTO " + probeTable + " (n) VALUES (9)").Error // 不带参数: 一次就送到服务端执行
	if !errors.Is(err, mysqldriver.ErrInvalidConn) {
		t.Fatalf("应报连接不可用, 实际 %v", err)
	}
	if took := time.Since(start); took > 3*testIOLimit {
		t.Errorf("用了 %v, 时限 (%v) 没起作用", took, testIOLimit)
	}
	mustCount(t, db, 4) // 原来 3 行 + 执行了一次; 重试的话会是 5 行
}

// 事务提交时卡住: database/sql 的 Commit 没有 ctx, 靠读时限返回。
func TestStalledLink_提交卡住按时返回(t *testing.T) {
	db, l := openLinked(t, 0)
	start := time.Now()
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("INSERT INTO "+probeTable+" (n) VALUES (?)", 9).Error; err != nil {
			return err
		}
		l.each(func(c *linkConn) { c.stalled.Store(true) })
		return nil
	})
	if err == nil {
		t.Fatal("提交没有回应, 应报错")
	}
	if took := time.Since(start); took > 5*testIOLimit {
		t.Errorf("用了 %v, 时限 (%v) 没起作用", took, testIOLimit)
	}
}

// 闲着的连接被服务端掐掉: 下一次请求不受影响 (读写都是)。
func TestStalledLink_闲置连接被掐断不影响下一次(t *testing.T) {
	db, l := openLinked(t, 0)
	mustCount(t, db, 3)
	l.each(func(c *linkConn) { c.cut() })
	time.Sleep(20 * time.Millisecond) // 等对端关闭到达

	if err := db.Exec("INSERT INTO "+probeTable+" (n) VALUES (?)", 4).Error; err != nil {
		t.Errorf("写: %v", err)
	}
	l.each(func(c *linkConn) { c.cut() })
	time.Sleep(20 * time.Millisecond)
	mustCount(t, db, 4)
}

// 语句发出去的那一刻被掐断: 读重试成功, 而且不用等到时限。
func TestStalledLink_发出语句时被掐断(t *testing.T) {
	db, l := openLinked(t, 0)
	mustCount(t, db, 3)
	l.each(func(c *linkConn) { c.cutOnRequest.Store(true) })
	start := time.Now()
	mustCount(t, db, 3)
	if took := time.Since(start); took >= testIOLimit {
		t.Errorf("用了 %v: 断开应立即重试, 不该等到时限 %v", took, testIOLimit)
	}
}

// ⭐ 保温: 闲置一段时间后同时来 3 条查询, 不再新建连接; 期间连接全被掐断也自己补回来。
//
// 查询要避开探活的那一刻 (探活时连接被占着, 查询会另建一条), 所以都在两次探活的正中间发。
func TestStalledLink_闲置后第一波不建连(t *testing.T) {
	const interval = 400 * time.Millisecond
	db, l := openLinked(t, interval)
	warmStart := time.Now() // 之后每隔 interval 探一次
	waitAccepted := func(n int64) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); l.accepted.Load() < n; time.Sleep(interval / 20) {
			if time.Now().After(deadline) {
				t.Fatalf("只建了 %d 条连接, 期望 %d", l.accepted.Load(), n)
			}
		}
	}
	firstWave := func(want int64) {
		t.Helper()
		// 闲置至少两次探活, 停在两次探活的正中间
		rounds := time.Since(warmStart)/interval + 3
		time.Sleep(time.Until(warmStart.Add(rounds*interval - interval/2)))
		before := l.accepted.Load()
		if before != want {
			t.Fatalf("闲置期间共建过 %d 条, 期望 %d (探活不该新建)", before, want)
		}
		var wg sync.WaitGroup
		for range 3 {
			wg.Go(func() {
				if n, err := countRows(context.Background(), db); err != nil || n != 3 {
					t.Errorf("查询 = %d, %v", n, err)
				}
			})
		}
		wg.Wait()
		if got := l.accepted.Load() - before; got != 0 {
			t.Errorf("第一波新建了 %d 条连接, 期望 0", got)
		}
	}
	waitAccepted(3)
	firstWave(3)

	l.each(func(c *linkConn) { c.cut() })
	waitAccepted(6)
	firstWave(6)
}

// 对照: 不保温时, 同样的闲置之后要新建连接 —— 证明上面的 0 是保温的结果。
func TestStalledLink_对照_不保温要建连(t *testing.T) {
	db, l := openLinked(t, 0)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetConnMaxIdleTime(100 * time.Millisecond)
	mustCount(t, db, 3)
	time.Sleep(1500 * time.Millisecond) // 回收器最快每秒跑一次
	before := l.accepted.Load()
	mustCount(t, db, 3)
	if got := l.accepted.Load() - before; got != 1 {
		t.Errorf("新建了 %d 条连接, 期望 1", got)
	}
}
