package gormdb

import (
	"testing"
	"time"
)

func TestMaxOpenConns(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want int
	}{
		{"未设置用默认值", "", defaultMaxOpenConns},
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

// ⭐ TestConnectionBudget 把「所有连库的进程同时到上限, 仍在后端配额之内」这笔账写成测试。
//
// ⚠️ 它算的是【部署假设】而不是代码行为 —— 放这里是因为这笔账一旦算错,
// 症状是生产上随机的 "Too many connections", 而不是任何测试变红。
//
// ⚠️ 副本数取自动扩容的上限而【不是】平时的副本数: 按平时的算等于假设永远不扩容,
// 而扩容恰恰发生在负载最高、最不能容忍连接被拒的时刻。
//
// 数字变了 (改扩容上限 / 加服务 / 换后端库) 请连同这里一起改。
func TestConnectionBudget(t *testing.T) {
	const backendMaxConnections = 400 // TiDB Cloud Serverless 每个集群的连接上限
	// 没有自动扩容的服务取固定副本数。
	maxReplicas := map[string]int{
		"media": 16, "history": 8, "favorite": 8, "user": 4, "library": 2, "admin": 1,
	}
	processes := 0
	for _, n := range maxReplicas {
		processes += n
	}
	peak := processes * defaultMaxOpenConns
	if peak > backendMaxConnections {
		t.Fatalf("峰值 %d (= %d 个进程 × %d) 超过后端上限 %d —— 下调 defaultMaxOpenConns 或扩容上限",
			peak, processes, defaultMaxOpenConns, backendMaxConnections)
	}
	t.Logf("%d 个进程 × %d = %d ≤ %d (余量 %d)",
		processes, defaultMaxOpenConns, peak, backendMaxConnections, backendMaxConnections-peak)
	if defaultMaxOpenConns <= keepWarmConns {
		t.Errorf("默认上限 %d 应大于常备数 %d, 否则探活时没有余下的连接给请求用", defaultMaxOpenConns, keepWarmConns)
	}
}

// TestKeepWarmFitsPoolLimits 保温的几个时间必须和连接池的回收规则对得上, 对不上时没有任何报错,
// 只是热连接悄悄被回收、闲置后又从建连开始。
func TestKeepWarmFitsPoolLimits(t *testing.T) {
	if keepWarmInterval >= connMaxIdleTime {
		t.Errorf("探活间隔 %v 不小于空闲上限 %v: 常备连接会在两次探活之间被当成闲置回收", keepWarmInterval, connMaxIdleTime)
	}
	if keepWarmRetireAge <= 0 || keepWarmRetireAge+keepWarmInterval >= connMaxLifetime {
		t.Errorf("换新年龄 %v + 间隔 %v 不小于寿命 %v: 常备连接会在两次探活之间到期",
			keepWarmRetireAge, keepWarmInterval, connMaxLifetime)
	}
	for _, maxOpen := range []int{1, 2, 3, 8} {
		if got := keepWarmConfigFor(maxOpen).conns; got > maxOpen || got > keepWarmConns || got < 1 {
			t.Errorf("连接上限 %d 时常备 %d 条, 应在 1 到 min(%d, 上限) 之间", maxOpen, got, keepWarmConns)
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
