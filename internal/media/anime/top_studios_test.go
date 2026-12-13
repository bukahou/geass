package anime

import (
	"context"
	"errors"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
)

// studiosSQL 用 DryRun 生成 ListTopStudios 的 SQL (不连库, 代回参数)。
func studiosSQL(t *testing.T, limit int, order shared.FacetOrder) string {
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
	if _, err := (&repository{db: db}).ListTopStudios(context.Background(), limit, order); err != nil {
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
	sql := studiosSQL(t, 8, shared.FacetOrderCount)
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

// 最近更新: 日期是与计数同一批作品 (同一个 PARTITION) 里最晚的首播日; 没有首播日的取值排最后,
// 同日按部数、再按名字 —— 与 shared.FacetOrderLatest 的定义相同。默认顺序的 SQL 不受影响 (上一个测试)。
func Test工作室排名_最近更新的SQL(t *testing.T) {
	sql := studiosSQL(t, 8, shared.FacetOrderLatest)
	for _, want := range []string{
		studioMatch,
		"MAX(a.release_date) OVER (PARTITION BY s.studio) AS latest",
		"x.latest",
		"ORDER BY x.latest IS NULL, x.latest DESC, x.n DESC, x.studio ASC LIMIT 8",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("应含 %q, 实际:\n%s", want, sql)
		}
	}
	if sql := studiosSQL(t, 8, shared.FacetOrderCount); !strings.Contains(sql, "MAX(a.release_date) OVER (PARTITION BY s.studio) AS latest") {
		t.Fatalf("默认顺序也要给最新首播日, 实际:\n%s", sql)
	}
}

func Test工作室排名_不认识的顺序报错(t *testing.T) {
	_, err := (&repository{}).ListTopStudios(context.Background(), 8, shared.FacetOrder(99))
	if !errors.Is(err, shared.ErrFacetOrderUnknown) {
		t.Fatalf("不认识的顺序应报 ErrFacetOrderUnknown, 实际 %v", err)
	}
}
