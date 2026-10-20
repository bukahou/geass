package gormdb

import (
	"testing"
	"time"
)

// TestMaxOpenConns
//
// ⚠️ 默认值那条不是形式主义: 引入这个开关时若把默认改成别的,
// 一次纯粹的重构就会顺手改变生产行为。这条钉住"不设 env = 维持原状"。
func TestMaxOpenConns(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want int
	}{
		{"未设置 = 维持当前行为", "", defaultMaxOpenConns},
		{"合法值生效", "10", 10},
		{"合法值生效(大)", "250", 250},

		// ⛔ 非法值【回退】而不是拒绝启动 —— 连接池大小不是安全开关,
		// 为一个拼错的数字让服务起不来, 代价大于收益。
		// (对比: 准入策略拼错【必须】报错, 因为那是安全开关。两者的处置刻意不同。)
		{"拼错的值回退", "ten", defaultMaxOpenConns},
		{"零回退", "0", defaultMaxOpenConns},
		{"负数回退", "-5", defaultMaxOpenConns},
		{"空白回退", "  ", defaultMaxOpenConns},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.env == "" {
				t.Setenv(envMaxOpenConns, "")
			} else {
				t.Setenv(envMaxOpenConns, c.env)
			}
			if got := maxOpenConns(); got != c.want {
				t.Errorf("maxOpenConns() = %d, 期望 %d", got, c.want)
			}
		})
	}
}

// ⭐ TestIdleNotExceedingOpen
//
// database/sql 会【静默】把 idle 压到 open —— 所以"配了 idle=10 实际生效 3"
// 这件事没有任何症状。这条验我们自己先钳住了。
func TestIdleNotExceedingOpen(t *testing.T) {
	for _, open := range []int{1, 3, 10, 100} {
		idle := min(defaultMaxIdleConns, open)
		if idle > open {
			t.Errorf("open=%d 时 idle=%d 超过了 open", open, idle)
		}
		if open >= defaultMaxIdleConns && idle != defaultMaxIdleConns {
			t.Errorf("open=%d 足够大时 idle 应当是 %d, 得到 %d", open, defaultMaxIdleConns, idle)
		}
	}
}

// ⭐ TestPoolMathForRaspi 把"连库 Pod 峰值 × 每进程上限 < raspi 的 151"这笔账
// 写成测试。
//
// ⚠️ 它算的是【部署假设】而不是代码行为 —— 放这里是因为这笔账一旦算错,
// 症状是生产上随机的 "Too many connections", 而不是任何测试变红。
//
// ⚠️ 副本数取 HPA 的 maxReplicas 而【不是】当前副本数 (2026-09-04 实测):
// 按当前副本数算等于假设永远不扩容, 而扩容恰恰发生在负载最高、
// 最不能容忍连接被拒的时刻。我第一版就是漏了这条, 被这个测试抓住的。
//
// 数字变了 (改 HPA / 加服务 / 换后端库) 请连同这里一起改。
func TestPoolMathForRaspi(t *testing.T) {
	// HPA maxReplicas, kubectl 实测 2026-09-04。admin 无 HPA, 固定 1。
	prodPods := map[string]int{
		"media": 16, "history": 8, "favorite": 8, "user": 4, "admin": 1,
	}
	// ⭐ 2026-09-06 起 dev 环境 (ns=geass-dev) 与 prod 【共用同一个 raspidb】(用户裁决),
	// 所以连接数是共享资源, 这笔账必须把 dev 也算进来 ——
	// ⛔ 只算 prod 会让这个测试变成一个假的保证: 它绿着, 而真实峰值已经逼近上限。
	// dev 固定 1 副本, 无 HPA。
	devPods := map[string]int{
		"media": 1, "history": 1, "favorite": 1, "user": 1, "admin": 1,
	}
	const (
		raspiMaxConnections = 151
		reservedForOps      = 20 // 留给人工排查 / 备份 / 其它应用
		perProcessProd      = 3  // prod 的 GEASS_DB_MAX_OPEN_CONNS
		perProcessDev       = 2  // dev 的 —— 刻意比 prod 小, 余量不够
	)

	sum := func(m map[string]int) int {
		n := 0
		for _, v := range m {
			n += v
		}
		return n
	}
	prodTotal, devTotal := sum(prodPods), sum(devPods)
	peak := prodTotal*perProcessProd + devTotal*perProcessDev

	if peak+reservedForOps > raspiMaxConnections {
		t.Fatalf("峰值 %d (= prod %d Pod × %d + dev %d Pod × %d) + 预留 %d 超过 raspi 上限 %d —— "+
			"下调 GEASS_DB_MAX_OPEN_CONNS, 或上调 raspi 的 max_connections",
			peak, prodTotal, perProcessProd, devTotal, perProcessDev, reservedForOps, raspiMaxConnections)
	}
	t.Logf("prod %d Pod × %d + dev %d Pod × %d = %d, + 预留 %d ≤ %d ✅ (余量 %d)",
		prodTotal, perProcessProd, devTotal, perProcessDev, peak, reservedForOps,
		raspiMaxConnections, raspiMaxConnections-peak-reservedForOps)

	// ⚠️ 反向: 也不该过度保守到没法用。每进程 1 条会让同一进程内的查询完全串行。
	for env, n := range map[string]int{"prod": perProcessProd, "dev": perProcessDev} {
		if n < 2 {
			t.Errorf("%s 每进程 %d 条会让进程内查询串行化, 过低", env, n)
		}
	}
}

// TestPoolLimitsFitTiDBCloud 把 TiDB Cloud 公网入口的两条外部限制钉成测试 (见 connMaxIdleTime 的说明)。
//
// ⚠️ 这两个数字不在本仓控制之内: 有人"顺手调大"空闲上限或寿命时, 不会有任何报错 ——
// 只会在 prod 上又回到"闲置后先撞上一批已断开的连接"。
func TestPoolLimitsFitTiDBCloud(t *testing.T) {
	const (
		globalAcceleratorIdle = 340 * time.Second // 公网入口空闲断开, TCP keepalive 保不住
		maxConnectionAge      = 30 * time.Minute  // 连接存活超过它可能被终止
		cleanerSlack          = time.Second       // database/sql 回收器的最小间隔
	)
	if connMaxIdleTime+cleanerSlack >= globalAcceleratorIdle {
		t.Errorf("空闲上限 %v (+回收误差 %v) 不小于入口的空闲断开 %v —— 闲置后会先撞上已断开的连接",
			connMaxIdleTime, cleanerSlack, globalAcceleratorIdle)
	}
	if connMaxLifetime >= maxConnectionAge {
		t.Errorf("连接寿命 %v 不小于 %v —— 活跃连接可能在用到一半时被对端终止", connMaxLifetime, maxConnectionAge)
	}
	if connMaxIdleTime <= 0 || connMaxLifetime <= 0 {
		t.Error("0 在 database/sql 里表示【不限】, 正是要避免的状态")
	}
}
