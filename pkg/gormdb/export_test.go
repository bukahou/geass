package gormdb

import (
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// OpenWithLimits 走生产的装配路径, 只把时间缩短 (给 stalled_link_test.go 用真驱动、真库测)。
// warmInterval 为 0 = 不保温。
func OpenWithLimits(dsn string, ioLimit, warmInterval time.Duration) (*gorm.DB, func(), error) {
	dsnConfig, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		return nil, nil, err
	}
	connector, err := newMySQLConnector(dsnConfig, ioLimit)
	if err != nil {
		return nil, nil, err
	}
	db, closeDB, err := openGormDB(connector, dsnConfig, openConfig{ioLimit: ioLimit})
	if err != nil || warmInterval == 0 {
		return db, closeDB, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, nil, err
	}
	cfg := keepWarmConfigFor(maxOpenConns())
	cfg.interval, cfg.pingLimit = warmInterval, ioLimit
	stop := startKeepWarm(pool, cfg, nil)
	return db, func() { stop(); closeDB() }, nil
}
