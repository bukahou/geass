// Package gormdb 是跨服务共享的 DB 连接初始化 (GORM + MySQL/TiDB)。
//
// 历史: 最初在 internal/media/db, 经 history → favorite 两次复制后,
// 第 4 次 (user) 触发"复制 3 次必抽象"规则, 上提到 pkg/gormdb/。
//
// 跨服务一致性:
//   - 4 个服务 (media / history / favorite / user) 共享同一份 GORM 配置
//   - 连接池参数统一 (MaxOpen 可经 env 覆盖, 见 maxOpenConns)
//   - Logger 配置统一 (IgnoreRecordNotFoundError + 无 ANSI 色码)
package gormdb

import (
	"log"
	"log/slog"
	"os"
	"strconv"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// NewGormDB 初始化 GORM MySQL/TiDB 连接并配置连接池。
//
// dsn 格式: "user:password@tcp(host:port)/dbname?charset=utf8mb4&parseTime=True&loc=Local"
// TiDB Cloud 需带 ?tls=true (或 ?tls=preferred), 详见 TiDB Cloud connection string 文档。
//
// 连接池参数:
//   - MaxIdleConns:    10  (空闲连接上限, 避免短查询频繁建连)
//   - MaxOpenConns:    见 maxOpenConns —— 默认 100, 可经 env 下调
//   - ConnMaxIdleTime / ConnMaxLifetime: 见 connMaxIdleTime 的说明 (受 TiDB Cloud 入口的限制)
//
// Logger 配置: 忽略"找不到记录"警告 (业务正常场景, 不是错误), 保留 slow query / 真实 DB error。
func NewGormDB(dsn string) (*gorm.DB, error) {
	gormLogger := logger.New(
		log.New(os.Stdout, "", log.LstdFlags),
		logger.Config{
			SlowThreshold:             time.Second,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,  // GetByID 找不到是业务正常, 不打 warn
			Colorful:                  false, // JSON 日志环境不输出 ANSI 色码
		},
	)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: gormLogger,
		// TranslateError 把驱动特定的错误翻译成 GORM 的哨兵错误
		// (1062 → gorm.ErrDuplicatedKey 等), 让业务层能用 errors.Is 判断。
		//
		// 不开的话只有两条路: 要么 import go-sql-driver 去匹配错误码 (业务层
		// 就此绑死驱动), 要么解析错误字符串 (随 MySQL/TiDB 版本漂移)。
		//
		// 对现有代码零影响 —— 它只是【多】翻译几种错误, 已在用的
		// gorm.ErrRecordNotFound 行为完全不变。
		TranslateError: true,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	maxOpen := maxOpenConns()
	sqlDB.SetMaxOpenConns(maxOpen)
	// ⚠️ idle 不得超过 open —— database/sql 会静默把 idle 压到 open,
	// 于是"配了 idle=10 实际生效 5"这件事没有任何症状。显式钳一下并说明。
	sqlDB.SetMaxIdleConns(min(defaultMaxIdleConns, maxOpen))
	sqlDB.SetConnMaxIdleTime(connMaxIdleTime)
	sqlDB.SetConnMaxLifetime(connMaxLifetime)
	return db, nil
}

// 连接的空闲上限与寿命 —— 由 TiDB Cloud 公网入口的两条限制决定 (prod 用 TiDB Cloud)。
//
// TiDB Cloud 文档 (Serverless limitations / Connection parameters):
//   - 公网入口经 AWS Global Accelerator, 【空闲 340 秒】的连接会被断开, 且 TCP keepalive 保不住
//   - 连接存活超过 30 分钟也可能被终止; 官方建议 maxLifetime 从 5 分钟起
//
// ⚠️ TiDB 自己的 wait_timeout 是 28800 (8 小时, prod 只读查询实测) —— 断开来自链路, 不是 TiDB。
//
// 2026-10-20 之前寿命是 1 小时、不设空闲上限: 闲置 6 分钟以上, 池里就全是已被对端断开的连接。
// 驱动能识别并换新连接 (日志 "closing bad idle connection: EOF"), 不报错但要现建连接 ——
// 实测断连同一秒的请求明显变慢 (media p90 205–237ms vs 平时 85–92ms)。
//
// ⭐ 空闲上限 4 分钟: database/sql 会在最早到期的那条连接到期时回收 (不是固定周期扫描),
// 所以实际空闲最多约 4 分钟 + 1 秒, 离 340 秒留出余量。
// ⚠️ 这一步只是不再去碰已断开的连接; 闲置后的第一个请求【仍要建连】—— 想连它也省掉,
// 得用应用层定时 ping 保温 (用户 2026-10-20 裁定先不做, 上线后实测再议)。
// ⭐ 寿命 25 分钟: 赶在 30 分钟的终止之前主动换新, 活跃连接不会在用到一半时被掐断。
// dev 用集群内 devdb, 没有这两条限制; 同一套参数在那里只是多一点重建连接, 无害。
const (
	connMaxIdleTime = 4 * time.Minute
	connMaxLifetime = 25 * time.Minute
)

const (
	defaultMaxIdleConns = 10

	// defaultMaxOpenConns 是【当前行为】, ⛔ 不是推荐值。
	//
	// 引入这个开关时把默认值定成别的, 等于让一次纯粹的重构顺手改变生产行为 ——
	// 要调整应当是一次显式的、单独的决定 (即在部署里设 env)。
	defaultMaxOpenConns = 100

	envMaxOpenConns = "GEASS_DB_MAX_OPEN_CONNS"
)

// maxOpenConns 取每进程的连接上限。
//
// # 为什么必须可配
//
// 这个数是【按后端数据库的容量】定的, 而同一份代码会连不同的库:
//
//	TiDB Cloud Serverless —— 配额很高, 100 没问题
//	raspi5 MySQL          —— max_connections=151, 而连库的 Pod 有 9 个,
//	                          每个 100 就是潜在 900, 超限 6 倍
//
// ⚠️ 超限的症状是随机的 "Too many connections", 不是干净的启动失败 ——
// 平时 5 个用户碰不到, 一次突发或 HPA 扩容就中招。所以它必须能按部署调,
// ⛔ 而不是在代码里写死一个"两边都凑合"的中间值。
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
