package anime

import (
	"context"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// studiosSQL 用 DryRun 生成 ListTopStudios 的 SQL (不连库, 代回参数)。
func studiosSQL(t *testing.T, limit int) string {
	t.Helper()
	db, err := gorm.Open(
		mysql.New(mysql.Config{DSN: "dry:run@tcp(127.0.0.1:3306)/x", SkipInitializeWithVersion: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true},
	)
	if err != nil {
		t.Fatalf("构造 DryRun DB 失败: %v", err)
	}
	var sql string
	_ = db.Callback().Query().After("gorm:query").Register("capture", func(tx *gorm.DB) {
		sql = tx.Dialector.Explain(tx.Statement.SQL.String(), tx.Statement.Vars...)
	})
	if _, err := (&repository{db: db}).ListTopStudios(context.Background(), limit); err != nil {
		t.Fatalf("DryRun 不该出错: %v", err)
	}
	if sql == "" {
		t.Fatal("没有生成 SQL, DryRun 没生效 —— 下面的断言全都不算数")
	}
	return sql
}

// ⭐ 计数口径钉在 SQL 上: 与 ListByStudio 同为「按字面包含」(通配符先转义), 不是等值 GROUP BY ——
// 否则图块上「GONZO 1 部」点进去 by-facet 却是 2 部 (联合制作那部也含 GONZO)。
// 配图是每个取值下评分最高、同分 id 最大那部; 顺序 (count DESC, studio ASC) 是全序。
func Test工作室排名_SQL口径(t *testing.T) {
	sql := studiosSQL(t, 8)
	for _, want := range []string{
		"SELECT DISTINCT `studio` FROM `anime` WHERE studio IS NOT NULL AND studio <> ''",
		studioMatch,
		"COUNT(*) OVER (PARTITION BY s.studio) AS n",
		"ROW_NUMBER() OVER (PARTITION BY s.studio ORDER BY a.rating DESC, a.id DESC) AS rn",
		"x.rn = 1",
		"ORDER BY x.n DESC, x.studio ASC LIMIT 8",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("应含 %q, 实际:\n%s", want, sql)
		}
	}
	// 阴性对照: 等值匹配会让联合制作只算进它自己那个取值。
	if strings.Contains(sql, "a.studio = s.studio") {
		t.Fatalf("不该用等值匹配, 实际:\n%s", sql)
	}
}
