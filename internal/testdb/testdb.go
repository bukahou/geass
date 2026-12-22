// Package testdb 是落库测试连库的唯一入口 (只给 _test.go 用)。
//
//	GEASS_TEST_DB_DSN       测试库 DSN; 没设时跳过落库测试
//	GEASS_TEST_DB_REQUIRED  设为 1 时 (CI), 没设 DSN 直接失败 —— ⛔ 不让落库测试在流水线里静默跳过
//
// ⚠️ 刻意不复用服务运行时的 DSN 变量: 跑落库测试会建表、写数据, 必须是一个有意识的动作。
// ⚠️ 连接走 pkg/gormdb, 与生产同一套 GORM 配置 (尤其 TranslateError: 唯一冲突翻成 gorm.ErrDuplicatedKey);
// 测试自己开连接会让验出来的行为与生产不同。
package testdb

import (
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/gormdb"
)

const (
	dsnEnv      = "GEASS_TEST_DB_DSN"
	requiredEnv = "GEASS_TEST_DB_REQUIRED"

	// statementLimit 单条语句的时限: 比服务里的宽, 测试要建库建表, 流水线的机器也慢。
	statementLimit = time.Minute
)

// DSN 返回测试库的连接串, 给要自己开连接池的测试 (pkg/gormdb) 用。没设时: 本地跳过, CI 失败。
func DSN(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		if os.Getenv(requiredEnv) == "1" {
			t.Fatalf("%s=1 但没设 %s: 落库测试不能在这里跳过", requiredEnv, dsnEnv)
		}
		t.Skipf("未设置 %s, 跳过落库测试", dsnEnv)
	}
	return dsn
}

// Open 连测试库 (没有 DSN 时见 DSN)。
func Open(t testing.TB) *gorm.DB {
	t.Helper()
	dsn := DSN(t)
	db, closeDB, err := gormdb.NewGormDB(dsn, gormdb.ForTests(statementLimit))
	if err != nil {
		t.Fatalf("连接测试库失败: %v", err)
	}
	t.Cleanup(closeDB)
	return db
}
