// Package gormdb 是跨服务共享的 DB 连接初始化 (GORM + MySQL/TiDB)。
//
// 历史: 最初在 internal/media/db, 经 history → favorite 两次复制后,
// 第 4 次 (user) 触发"复制 3 次必抽象"规则, 上提到 pkg/gormdb/。
//
// 跨服务一致性:
//   - 4 个服务 (media / history / favorite / user) 共享同一份 GORM 配置
//   - 连接池参数 (MaxIdle=10 / MaxOpen=100 / Lifetime=1h) 统一
//   - Logger 配置统一 (IgnoreRecordNotFoundError + 无 ANSI 色码)
package gormdb

import (
	"log"
	"os"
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
// 连接池参数 (经验值, 后续可配置):
//   - MaxIdleConns:    10  (空闲连接上限, 避免短查询频繁建连)
//   - MaxOpenConns:    100 (并发上限, TiDB Cloud Serverless 注意配额)
//   - ConnMaxLifetime: 1h  (连接最长存活, 避免 mysql 8h 默认超时)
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
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)
	return db, nil
}
