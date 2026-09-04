package repository

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 这组测试需要一个真实的 MySQL/TiDB, 走 opt-in:
//
//	GEASS_TEST_DB_DSN='bukahou:bukahou123@tcp(127.0.0.1:3306)/geass_v2?parseTime=true' go test ./internal/user/repository/
//
// ⚠️ 刻意【不复用】服务运行时的 DSN 变量 —— 让「跑这组测试」必须是一个
// 有意识的动作, 因为它会建表、写数据。表名带 test_ 前缀且用后即删。
//
// ⚠️ 为什么这组必须连真库而不能用内存实现代替:
// 本文件要验的两件事 (原子自增、排序规则折叠) 都是【数据库的行为】,
// 用内存假实现去验等于让验证工具和被验证对象共享同一个盲区 ——
// 它会全绿, 而生产会错。
const dsnEnv = "GEASS_TEST_DB_DSN"

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("未设置 %s, 跳过落库测试", dsnEnv)
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("连接测试库失败: %v", err)
	}
	return db
}

// createFailureTable 建一张失败计数表。collate 为空表示【不写 COLLATE】——
// 那正是本文件要证明其危险性的写法。
func createFailureTable(t *testing.T, db *gorm.DB, table, collate string) {
	t.Helper()
	keyCol := "`key` VARCHAR(255) NOT NULL"
	if collate != "" {
		keyCol += " COLLATE " + collate
	}
	ddl := fmt.Sprintf(`CREATE TABLE %s (
		%s,
		count INT NOT NULL DEFAULT 0,
		first_fail_at DATETIME NOT NULL,
		last_fail_at DATETIME NOT NULL,
		PRIMARY KEY (`+"`key`"+`),
		KEY idx_last_fail (last_fail_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`, table, keyCol)

	db.Exec("DROP TABLE IF EXISTS " + table)
	if err := db.Exec(ddl).Error; err != nil {
		t.Fatalf("建表 %s 失败: %v", table, err)
	}
	t.Cleanup(func() { db.Exec("DROP TABLE IF EXISTS " + table) })
}

func collationOf(t *testing.T, db *gorm.DB, table, column string) string {
	t.Helper()
	var c string
	err := db.Raw(`SELECT COLLATION_NAME FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`,
		table, column).Scan(&c).Error
	if err != nil {
		t.Fatalf("查排序规则失败: %v", err)
	}
	return c
}

// ⭐ TestKeyCollation_必须在DDL里钉死
//
// 这是本文件最重要的一条。它证明:「不写 COLLATE」不是风格问题, 而是
// 会让计数键的折叠规则跟着【服务器默认值】走 —— 换一个数据库就换一套规则,
// 而这个漂移没有任何症状: 表建得出来、写得进去、读得出来, 只是桶对不上。
//
// 后果具体是: users.username 若大小写不敏感, 而计数键大小写敏感,
// 那么 Alice 与 alice 落进两个桶却是同一个用户 —— 一个长度 N 的用户名
// 有 2^N 个大小写变体, 退避被完全绕开。
func TestKeyCollation_必须在DDL里钉死(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	// 用户名列的排序规则 —— 这是计数键必须对齐的那个目标。
	target := collationOf(t, db, "users", "username")
	if target == "" {
		t.Skip("本库没有 users.username, 跳过")
	}
	var serverDefault string
	db.Raw("SELECT @@collation_server").Scan(&serverDefault)
	t.Logf("本库: users.username = %s / 服务器默认值 = %s", target, serverDefault)

	t.Run("不写COLLATE会继承服务器默认值", func(t *testing.T) {
		createFailureTable(t, db, "test_failures_nocollate", "")
		got := collationOf(t, db, "test_failures_nocollate", "key")
		t.Logf("不写 COLLATE 得到: %s", got)

		if got != target {
			t.Logf("⭐ 已复现漂移: 计数键 %s ≠ 用户名列 %s —— 这正是必须钉死的理由", got, target)
		} else {
			t.Logf("⚠️ 本库的服务器默认值恰好等于目标, 所以这里没有复现出漂移。" +
				"⛔ 但这【不是】可以不写 COLLATE 的理由 —— 换一个数据库就会漂, 而且无症状")
		}
	})

	t.Run("写死COLLATE则与用户名列一致", func(t *testing.T) {
		createFailureTable(t, db, "test_failures_pinned", target)
		if got := collationOf(t, db, "test_failures_pinned", "key"); got != target {
			t.Fatalf("钉死后仍不一致: %s ≠ %s", got, target)
		}
	})

	t.Run("⭐ 钉死之后, 用户名的等价变体落进同一个桶", func(t *testing.T) {
		// ⚠️ 见证串必须【从当前库的实际排序规则推导】, 不能写死。
		//
		// 我在这里连错两次:
		//   ① 先凭直觉写「alice/ALICE」——  在本地 MySQL 上不成立
		//      (server default = utf8mb4_0900_ai_ci, 也折叠大小写)。
		//   ② 于是改写死「strase/straße」—— 在生产 TiDB 上又过于保守
		//      (server default = utf8mb4_bin, 逐字节比, 连 alice/ALICE 都分歧)。
		//
		// 两次测量各自都对, 错在【拿一个环境的测量下普遍结论】。
		// 所以这里改成: 给一组候选, 挑出在【本库】上真正有判别力的那一对。
		a, b, ok := discriminatingPair(t, db, target, serverDefault)
		if !ok {
			t.Skipf("本库上 %s 与 %s 在候选串上无分歧, 需补充候选", target, serverDefault)
		}
		t.Logf("本库的见证串: %q / %q", a, b)

		createFailureTable(t, db, "test_failures_fold", target)
		store := NewFailureStore(db, "test_failures_fold")
		now := time.Now()

		if _, err := store.Bump(ctx, a, now); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Bump(ctx, b, now); err != nil {
			t.Fatal(err)
		}

		st, err := store.Peek(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		if st.Count != 2 {
			t.Fatalf("%q 与 %q 在 users 那一侧是同一个用户, 计数也必须落进同一个桶 (count=2), "+
				"实际 count=%d —— 计数键的排序规则与用户名列不一致, "+
				"攻击者换一个等价写法即可绕开退避", a, b, st.Count)
		}
	})

}

func TestFailureStore_基本(t *testing.T) {
	db := openTestDB(t)
	createFailureTable(t, db, "test_failures_basic", "")
	store := NewFailureStore(db, "test_failures_basic")
	ctx := context.Background()
	now := time.Now().Truncate(time.Second)

	t.Run("没有记录时是零计数而不是错误", func(t *testing.T) {
		st, err := store.Peek(ctx, "nobody")
		if err != nil {
			t.Fatalf("查不到不应当报错: %v", err)
		}
		if st.Count != 0 {
			t.Errorf("期望 0, 得到 %d", st.Count)
		}
	})

	t.Run("Bump 返回自增后的状态", func(t *testing.T) {
		st, err := store.Bump(ctx, "u1", now)
		if err != nil {
			t.Fatal(err)
		}
		if st.Count != 1 {
			t.Fatalf("首次 Bump 应当返回 1, 得到 %d", st.Count)
		}

		st2, _ := store.Bump(ctx, "u1", now.Add(time.Minute))
		if st2.Count != 2 {
			t.Fatalf("二次 Bump 应当返回 2, 得到 %d", st2.Count)
		}
		if !st2.FirstFailAt.Equal(st.FirstFailAt) {
			t.Error("FirstFailAt 应当保持首次的值")
		}
		if !st2.LastFailAt.After(st2.FirstFailAt) {
			t.Error("LastFailAt 应当被推到当次")
		}
	})

	t.Run("Reset 清零", func(t *testing.T) {
		_, _ = store.Bump(ctx, "u2", now)
		if err := store.Reset(ctx, "u2"); err != nil {
			t.Fatal(err)
		}
		if st, _ := store.Peek(ctx, "u2"); st.Count != 0 {
			t.Errorf("Reset 之后应当是 0, 得到 %d", st.Count)
		}
	})

	t.Run("Reset 不存在的键不报错", func(t *testing.T) {
		if err := store.Reset(ctx, "never-existed"); err != nil {
			t.Errorf("不应当报错: %v", err)
		}
	})
}

// ⭐ TestFailureStore_Bump必须原子
//
// 并发 50 个 Bump, 最终计数必须【正好】是 50。
//
// 若实现写成「先 Peek 再 Save」, 多个并发请求会读到同一个旧值, 最终计数
// 小于 50 —— 计数丢失, 退避形同虚设, 而这个丢失没有任何症状。
func TestFailureStore_Bump必须原子(t *testing.T) {
	db := openTestDB(t)
	createFailureTable(t, db, "test_failures_atomic", "")
	store := NewFailureStore(db, "test_failures_atomic")
	ctx := context.Background()
	now := time.Now()

	const n = 50
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := store.Bump(ctx, "hot", now); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发 Bump 出错: %v", err)
	}

	st, err := store.Peek(ctx, "hot")
	if err != nil {
		t.Fatal(err)
	}
	if st.Count != n {
		t.Fatalf("并发 %d 次 Bump 后计数应当正好是 %d, 实际 %d —— "+
			"少了说明存在读-改-写竞态, 攻击者并发即可让计数丢失", n, n, st.Count)
	}
}

func TestPurgeFailuresBefore(t *testing.T) {
	db := openTestDB(t)
	createFailureTable(t, db, "test_failures_purge", "")
	store := NewFailureStore(db, "test_failures_purge")
	ctx := context.Background()
	now := time.Now()

	_, _ = store.Bump(ctx, "old", now.Add(-48*time.Hour))
	_, _ = store.Bump(ctx, "fresh", now)

	deleted, err := PurgeFailuresBefore(ctx, db, "test_failures_purge", now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Fatalf("应当只删掉 1 行, 实际 %d", deleted)
	}
	if st, _ := store.Peek(ctx, "fresh"); st.Count != 1 {
		t.Error("保留期内的行不应被删")
	}
	if st, _ := store.Peek(ctx, "old"); st.Count != 0 {
		t.Error("保留期外的行应当已删")
	}
}

// collationEq 问数据库: 在指定排序规则下, 这两个串相等吗。
//
// ⚠️ 刻意由【数据库】回答而不是在 Go 里判断 —— 我们要验的正是数据库的折叠规则,
// 在 Go 侧自己实现一份判断等于用一份摹本去验原件, 摹本错了测试还是绿的。
func collationEq(t *testing.T, db *gorm.DB, collation, a, b string) bool {
	t.Helper()
	var v int
	err := db.Raw(fmt.Sprintf(
		"SELECT CONVERT(? USING utf8mb4) COLLATE %s = CONVERT(? USING utf8mb4) COLLATE %s",
		collation, collation), a, b).Scan(&v).Error
	if err != nil {
		t.Fatalf("比较失败 (%s): %v", collation, err)
	}
	return v == 1
}

// witnessCandidates 是一组「可能触发排序规则分歧」的串对。
//
// 覆盖三类折叠差异: 大小写 · ß 展开 · 连字与重音。
// 不同数据库的服务器默认值不同, 命中哪一对由 discriminatingPair 现场决定。
var witnessCandidates = [][2]string{
	{"alice", "ALICE"},    // 大小写 —— 生产 TiDB (utf8mb4_bin) 在此分歧
	{"strase", "straße"},  // ß=s vs ß=ss —— 本地 MySQL (0900_ai_ci) 在此分歧
	{"strasse", "straße"}, // 同上, 反方向
	{"ae", "æ"},           // 连字
	{"jose", "josé"},      // 重音
}

// discriminatingPair 找出一对串, 它在【用户名列】的规则下是同一个用户,
// 但在【服务器默认值】下是两个不同的键 —— 那正是「忘写 COLLATE」会造成的
// 可绕开退避的场景。找不到就返回 ok=false, 由调用方决定跳过还是报错。
func discriminatingPair(t *testing.T, db *gorm.DB, target, serverDefault string) (string, string, bool) {
	t.Helper()
	for _, c := range witnessCandidates {
		sameUser := collationEq(t, db, target, c[0], c[1])
		sameKey := collationEq(t, db, serverDefault, c[0], c[1])
		if sameUser && !sameKey {
			return c[0], c[1], true
		}
	}
	return "", "", false
}

// ⭐ TestCollation漂移的见证串
//
// 上面那条测试证明了「不写 COLLATE 会漂」, 这条证明「漂了会出事」——
// 而且是【实测】出来的, 不是推演。
//
// 一开始我在注释里举的例子是「Alice 与 alice 落进两个桶」。实测推翻了它:
// general_ci 与 0900_ai_ci 都折叠大小写, 大小写根本不是这两者的分歧点。
// 真正的分歧在 ß, 而且两个方向都有:
//
//	strase  vs straße —— users 认作同一用户, 计数键认作两个键 → 退避可绕开
//	strasse vs straße —— users 认作两个用户, 计数键认作同一个键 → 打 A 锁死 B
//
// 保留这条测试的意义: 见证串是【这两条排序规则的性质】, 不是我们的选择。
// 哪天有人「顺手」改了任一侧的排序规则, 这条会红。
func TestCollation漂移的见证串(t *testing.T) {
	db := openTestDB(t)

	target := collationOf(t, db, "users", "username")
	if target == "" {
		t.Skip("本库没有 users.username")
	}
	var serverDefault string
	db.Raw("SELECT @@collation_server").Scan(&serverDefault)
	if serverDefault == target {
		t.Skipf("本库服务器默认值与目标同为 %s, 无漂移可见证", target)
	}
	t.Logf("users.username = %s / 服务器默认值 = %s", target, serverDefault)

	diverged := 0
	for _, c := range witnessCandidates {
		sameUser := collationEq(t, db, target, c[0], c[1])
		sameKey := collationEq(t, db, serverDefault, c[0], c[1])
		if sameUser == sameKey {
			continue
		}
		diverged++
		switch {
		case sameUser && !sameKey:
			t.Logf("⛔ %q/%q: users 视作同一用户, 计数键视作两个键 → 退避可被绕开", c[0], c[1])
		default:
			t.Logf("⛔ %q/%q: users 视作两个用户, 计数键视作同一个键 → 打 A 锁死 B", c[0], c[1])
		}
	}

	if diverged == 0 {
		t.Fatalf("两条排序规则 (%s / %s) 在全部候选串上都一致 —— "+
			"要么排序规则被改过, 要么候选覆盖不足。⛔ 不要因为它变绿就认为可以不写 COLLATE, "+
			"应先补充候选串确认", target, serverDefault)
	}
	t.Logf("共见证到 %d 处分歧 —— 这就是必须在 DDL 里钉死 COLLATE 的实测理由", diverged)
}

// ⭐ TestRealTables_排序规则必须与用户名列一致
//
// 上面那些测试用的是临时表, 验的是【原理】。这一条验的是【本库真正部署的那两张表】——
// 原理对而迁移写错了, 前面全绿, 生产照样漏。
//
// 这是唯一一条会因为「某个环境的迁移执行错了」而变红的测试, 因此:
//
//	⛔ 不要因为某个环境没建表就把它改成 Skip 掉了事 —— 那正好抹掉它的全部作用。
//	✅ 表不存在时报出「这个库还没跑迁移」, 让缺失可见。
func TestRealTables_排序规则必须与用户名列一致(t *testing.T) {
	db := openTestDB(t)

	target := collationOf(t, db, "users", "username")
	if target == "" {
		t.Skip("本库没有 users.username")
	}

	var n int64
	db.Raw(`SELECT COUNT(*) FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?`, TableFailureAccount).Scan(&n)
	if n == 0 {
		t.Fatalf("本库还没有 %s —— 迁移 migrations/001 未执行。"+
			"⛔ 不要把这条改成 Skip: 它的作用就是让「忘了跑迁移」这件事可见", TableFailureAccount)
	}

	t.Run("账号维度: 必须与 users.username 同规则", func(t *testing.T) {
		got := collationOf(t, db, TableFailureAccount, "key")
		t.Logf("%s.key = %s / users.username = %s", TableFailureAccount, got, target)
		if got != target {
			t.Fatalf("排序规则不一致 (%s ≠ %s) —— 同一个用户会占多个计数桶, 退避可被绕开。"+
				"修法是改 DDL 钉死 COLLATE, ⛔ 不是在 Go 侧加一层规范化", got, target)
		}
	})

	t.Run("IP 维度: 必须逐字节精确, 不得折叠", func(t *testing.T) {
		got := collationOf(t, db, TableFailureIP, "key")
		t.Logf("%s.key = %s", TableFailureIP, got)
		if got != "utf8mb4_bin" {
			t.Fatalf("IP 键的排序规则是 %s, 期望 utf8mb4_bin —— "+
				"IP 是字节串, 任何折叠都会让两个不同的地址共用一个计数桶", got)
		}
	})

	t.Run("⭐ 两张表必须是两个独立计数器", func(t *testing.T) {
		// 同一个键写进两张表, 计数必须各自独立 —— 若有人「优化」成一张共享表,
		// 或把两个 store 指向同一张表, 这条会红。
		ctx := context.Background()
		acct := NewFailureStore(db, TableFailureAccount)
		ip := NewFailureStore(db, TableFailureIP)
		key := fmt.Sprintf("__probe_%d", time.Now().UnixNano())
		t.Cleanup(func() {
			_ = acct.Reset(ctx, key)
			_ = ip.Reset(ctx, key)
		})

		now := time.Now()
		if _, err := acct.Bump(ctx, key, now); err != nil {
			t.Fatal(err)
		}
		st, err := ip.Peek(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		if st.Count != 0 {
			t.Fatalf("只往账号维度写了一次, IP 维度却读到 count=%d —— "+
				"两个维度共用了存储, 等价于合成复合键, 而复合键被两个维度的轮换分别绕开", st.Count)
		}
	})
}
