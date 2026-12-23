package testdb

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

// OpenIsolated 建一个只属于这个测试的库, 表结构从测试库逐张照搬 (CREATE TABLE … LIKE; 视图按定义重建), 结束时整库删除。
// 视图要写在它读的表后面。
//
// 给「整张表数一遍」的查询用: go test 并行跑多个包, 它们共用同一个测试库、各自往媒体表里插数据,
// 全表计数会数进别的包的行。没有 DSN 时与 Open 相同 (本地跳过, CI 失败)。
//
// ⚠️ 返回的连接池只有一条连接: 当前库是会话状态 (USE), 多开的连接会落回原来的测试库。
func OpenIsolated(t testing.TB, tables ...string) *gorm.DB {
	t.Helper()
	admin := Open(t)
	var source string
	if err := admin.Raw("SELECT DATABASE()").Scan(&source).Error; err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("%s_iso_%d", source, time.Now().UnixNano())
	if err := admin.Exec("CREATE DATABASE `" + name + "` DEFAULT CHARSET utf8mb4 COLLATE utf8mb4_general_ci").Error; err != nil {
		t.Fatalf("建隔离测试库失败: %v", err)
	}
	t.Cleanup(func() {
		if err := admin.Exec("DROP DATABASE `" + name + "`").Error; err != nil {
			t.Errorf("删隔离测试库 %s 失败: %v", name, err)
		}
	})
	for _, table := range tables {
		var view string
		if err := admin.Raw("SELECT view_definition FROM information_schema.views WHERE table_schema = ? AND table_name = ?", source, table).Scan(&view).Error; err != nil {
			t.Fatal(err)
		}
		if view != "" {
			if err := admin.Exec(fmt.Sprintf("CREATE VIEW `%s`.`%s` AS %s", name, table, strings.ReplaceAll(view, "`"+source+"`.", "`"+name+"`."))).Error; err != nil {
				t.Fatalf("照搬视图 %s 失败: %v", table, err)
			}
			continue
		}
		if err := admin.Exec(fmt.Sprintf("CREATE TABLE `%s`.`%s` LIKE `%s`.`%s`", name, table, source, table)).Error; err != nil {
			t.Fatalf("照搬表 %s 失败 (scripts/ci_test_schema.sh 没建它?): %v", table, err)
		}
	}

	db := Open(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	pool.SetConnMaxLifetime(0)
	pool.SetConnMaxIdleTime(0)
	if err := db.Exec("USE `" + name + "`").Error; err != nil {
		t.Fatalf("切到隔离测试库失败: %v", err)
	}
	return db
}
