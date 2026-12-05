package shared_test

import (
	"context"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
)

// captureSQL 用 DryRun 跑一次查询, 返回代回参数后的 SQL (不连库)。
func captureSQL(t *testing.T, run func(db *gorm.DB) error) string {
	t.Helper()
	var sql string
	db := dryRunDB(t)
	_ = db.Callback().Query().After("gorm:query").Register("capture", func(tx *gorm.DB) {
		sql = tx.Dialector.Explain(tx.Statement.SQL.String(), tx.Statement.Vars...)
	})
	if err := run(db); err != nil {
		t.Fatalf("DryRun 不该出错: %v", err)
	}
	if sql == "" {
		t.Fatal("没有生成 SQL, DryRun 没生效 —— 下面的断言全都不算数")
	}
	return sql
}

// ⭐ 计数口径与 ListUsedTagCounts 一致 (同一张关联表 GROUP BY、同一个全序、同一个 limit),
// 配图取每个标签下【评分最高、同分 id 最大】那部 —— 窗口函数里的 ORDER BY 就是这条规则本身。
func Test标签配图_SQL口径(t *testing.T) {
	src := shared.TagImageSource{
		JoinTable: "movie_tags", MediaTable: "movie", MediaFK: "movie_id",
		ImageExpr: "COALESCE(NULLIF(m.backdrop_url, ''), m.cover_url)",
	}
	sql := captureSQL(t, func(db *gorm.DB) error {
		_, err := shared.ListUsedTagCountsWithImage(context.Background(), db, src, 10)
		return err
	})
	for _, want := range []string{
		"SELECT tag_id, COUNT(*) AS n FROM `movie_tags` GROUP BY `tag_id` ORDER BY n DESC, tag_id ASC LIMIT 10",
		"ROW_NUMBER() OVER (PARTITION BY jt.tag_id ORDER BY m.rating DESC, m.id DESC) AS rn",
		"JOIN movie AS m ON m.id = jt.movie_id",
		"COALESCE(NULLIF(m.backdrop_url, ''), m.cover_url) AS image_path",
		"LEFT JOIN", "p.rn = 1",
		"ORDER BY c.n DESC, c.tag_id ASC",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("应含 %q, 实际:\n%s", want, sql)
		}
	}
}

// limit <= 0 = 不截 (与 ListUsedTagCounts 同一约定)。
func Test标签配图_不给limit不截(t *testing.T) {
	src := shared.TagImageSource{JoinTable: "anime_tags", MediaTable: "anime", MediaFK: "anime_id", ImageExpr: "m.cover_url"}
	sql := captureSQL(t, func(db *gorm.DB) error {
		_, err := shared.ListUsedTagCountsWithImage(context.Background(), db, src, 0)
		return err
	})
	if strings.Contains(sql, "LIMIT") {
		t.Fatalf("limit=0 时不该有 LIMIT, 实际:\n%s", sql)
	}
}

// 年份按 release_date 取、NULL 不计、年份升序。
func Test年份计数_SQL口径(t *testing.T) {
	sql := captureSQL(t, func(db *gorm.DB) error {
		_, err := shared.ListReleaseYearCounts(context.Background(), db, "drama")
		return err
	})
	want := "SELECT YEAR(release_date) AS y, COUNT(*) AS n FROM `drama` WHERE release_date IS NOT NULL GROUP BY `y` ORDER BY y ASC"
	if sql != want {
		t.Fatalf("SQL 不对:\n期望 %s\n实际 %s", want, sql)
	}
}

// 配图路径拼成完整 URL; 没有图的保持空串 (⛔ 不能拼成只有域名的坏地址)。
func Test标签配图_拼URL且空图为空串(t *testing.T) {
	rows := shared.TagImagesToURLs([]shared.TagCountImage{
		{TagID: 1, Count: 3, Image: "movie/x/backdrop.jpg"},
		{TagID: 2, Count: 1, Image: ""},
	}, shared.NewURLBuilder("https://cdn.example.com"))
	if rows[0].Image != "https://cdn.example.com/movie/x/backdrop.jpg" {
		t.Fatalf("应拼成完整 URL, 实际 %q", rows[0].Image)
	}
	if rows[1].Image != "" {
		t.Fatalf("没有图时应为空串, 实际 %q", rows[1].Image)
	}
}
