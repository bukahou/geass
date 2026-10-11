package history

import (
	"context"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// ⭐ 日记的领域过滤在 SQL 里 —— 假实现看不见 SQL, 这里用 GORM DryRun 只生成语句不连库, 断言过滤条件真的在里面。
// 阳性对照: types 为空时语句里【没有】media_type IN, 证明断言不是对任何语句都成立。
func Test日记查询_领域过滤进了SQL(t *testing.T) {
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: "u:p@tcp(127.0.0.1:1)/x?parseTime=true", SkipInitializeWithVersion: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	var last string
	capture := func(tx *gorm.DB) { last = tx.Statement.SQL.String() }
	// ⚠️ Scan 走 row 回调, Pluck / Find 走 query 回调 —— 两条都挂上
	_ = db.Callback().Query().After("gorm:query").Register("capture", capture)
	_ = db.Callback().Row().After("gorm:row").Register("capture_row", capture)
	s := &watchLogStore{db: db}
	ctx, uid := context.Background(), binuuid.ID{}

	for name, run := range map[string]func(types []string){
		"DaysInRange":      func(ty []string) { _, _ = s.DaysInRange(ctx, uid, "2026-10-01", "2026-10-31", "+09:00", ty) },
		"EntriesInRange":   func(ty []string) { _, _ = s.EntriesInRange(ctx, uid, "2026-10-01", "2026-10-31", "+09:00", ty) },
		"DistinctDaysUpTo": func(ty []string) { _, _ = s.DistinctDaysUpTo(ctx, uid, "2026-10-31", "+09:00", 30, ty) },
	} {
		run([]string{"anime", "drama"})
		if !strings.Contains(last, "media_type IN") {
			t.Errorf("%s: 带类型集合时 SQL 应含 media_type IN, 实际: %s", name, last)
		}
		run(nil)
		if strings.Contains(last, "media_type IN") {
			t.Errorf("%s: 不带类型时不该有 media_type IN, 实际: %s", name, last)
		}
	}
}
