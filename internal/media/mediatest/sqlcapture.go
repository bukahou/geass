// Package mediatest 是 media 各仓储测试共用的装置: 不连库, 只记下一段代码实际发出的 SQL。
//
// ⭐ 用它断言「列表查询不取只在详情用的大字段」这类只有看 SQL 才看得见的规则 ——
// 结果集上看不出来 (DryRun 不返回行), 而线上的症状只是响应变大, 零报错。
package mediatest

import (
	"strings"
	"sync"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// CaptureSQL 造一个只生成 SQL、不连库的 GORM 实例, 并返回「到目前为止发出的全部查询 SQL (绑定值已代入)」的读取函数。
//
// SkipInitializeWithVersion: 不去查服务端版本; DryRun: 只生成 SQL 不执行;
// DisableAutomaticPing: 开库时不 ping。三者合起来全程不连库。
func CaptureSQL(t *testing.T) (*gorm.DB, func() []string) {
	t.Helper()
	db, err := gorm.Open(
		mysql.New(mysql.Config{DSN: "dry:run@tcp(127.0.0.1:3306)/x", SkipInitializeWithVersion: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true},
	)
	if err != nil {
		t.Fatalf("构造 DryRun DB 失败: %v", err)
	}
	var (
		mu   sync.Mutex
		sqls []string
	)
	err = db.Callback().Query().After("gorm:query").Register("mediatest:capture", func(tx *gorm.DB) {
		mu.Lock()
		defer mu.Unlock()
		// 带上绑定值 (Explain 把 ? 换成值), 断言才看得见「匹配的是哪个名字」这一类事
		sqls = append(sqls, tx.Dialector.Explain(tx.Statement.SQL.String(), tx.Statement.Vars...))
	})
	if err != nil {
		t.Fatalf("注册 SQL 记录回调失败: %v", err)
	}
	return db, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), sqls...)
	}
}

// ListQuery 从记下的 SQL 里挑出取列表的那一条 (带 LIMIT 的 SELECT, 本身不是 COUNT)。没有时测试失败。
// ⚠️ 只看语句开头是不是计数: 列表的条件里可能有带 COUNT 的子查询 (题材 AND、单篇门槛)。
func ListQuery(t *testing.T, sqls []string) string {
	t.Helper()
	for _, s := range sqls {
		if strings.Contains(s, "LIMIT") && !strings.HasPrefix(strings.ToUpper(s), "SELECT COUNT(") {
			return s
		}
	}
	t.Fatalf("没有记到取列表的 SQL —— 下面的断言全都不算数。记到的: %q", sqls)
	return ""
}
