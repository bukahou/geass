package gormdb

import (
	"log/slog"
	"os"
	"strconv"
	"time"
)

// 连接的空闲上限与寿命 —— 由 TiDB Cloud 公网入口的两条限制决定。
//
// TiDB Cloud 文档 (Serverless limitations / Connection parameters):
//   - 公网入口经 AWS Global Accelerator, 【空闲 340 秒】的连接会被断开, 且 TCP keepalive 保不住
//   - 连接存活超过 30 分钟也可能被终止; 官方建议 maxLifetime 从 5 分钟起
//
// ⚠️ TiDB 自己的 wait_timeout 是 28800 (8 小时) —— 断开来自链路, 不是 TiDB。
// 不设空闲上限的话, 闲置几分钟后池里就全是已被对端断开的连接。
//
// 空闲上限 4 分钟: database/sql 会在最早到期的那条连接到期时回收 (不是固定周期扫描),
// 所以实际空闲最多约 4 分钟 + 1 秒, 离 340 秒留出余量。
// 常备的连接每 keepWarmInterval 探一次, 探一次就重新计空闲, 到不了这个上限;
// 突发时多开的连接没人探, 照常在 4 分钟后回收。
//
// 寿命 25 分钟: 赶在 30 分钟的终止之前主动换新, 活跃连接不会在用到一半时被掐断。
// 常备的连接由保温在到期之前换掉 (见 keepWarmRetireAge)。
const (
	connMaxIdleTime = 4 * time.Minute
	connMaxLifetime = 25 * time.Minute
)

const (
	defaultMaxIdleConns = 10

	// defaultMaxOpenConns 每个进程的连接上限。
	//
	// 按「所有连库的进程同时到上限, 仍在后端的连接配额之内」定 (这笔账见 TestConnectionBudget);
	// 后端配额更小的部署用 GEASS_DB_MAX_OPEN_CONNS 下调。
	defaultMaxOpenConns = 8

	envMaxOpenConns = "GEASS_DB_MAX_OPEN_CONNS"
)

// maxOpenConns 取每进程的连接上限。
//
// 这个数是【按后端数据库的容量】定的, 而同一份代码会连不同的库, 所以能按部署调。
// ⚠️ 超过后端配额的症状是随机的 "Too many connections", 不是干净的启动失败 ——
// 平时碰不到, 一次突发或扩容就中招。
//
// 取值非法时【回退到默认并留下日志】而不是拒绝启动: 连接池大小不是安全开关,
// 为一个拼错的数字让服务起不来, 代价大于收益。
func maxOpenConns() int {
	raw := os.Getenv(envMaxOpenConns)
	if raw == "" {
		return defaultMaxOpenConns
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		slog.Warn("连接池上限配置无效, 回退到默认值",
			"env", envMaxOpenConns, "value", raw, "fallback", defaultMaxOpenConns)
		return defaultMaxOpenConns
	}
	return n
}
