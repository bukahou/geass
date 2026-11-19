package shared

import (
	"os"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestLike_转义通配符(t *testing.T) {
	for in, want := range map[string]string{
		"进击":  "%进击%",
		"%":   `%\%%`,
		"a_b": `%a\_b%`,
		`a\b`: `%a\\b%`,
	} {
		if got := LikeContains(in); got != want {
			t.Errorf("LikeContains(%q) = %q, 期望 %q", in, got, want)
		}
	}
	if got := LikePrefix("20_"); got != `20\_%` {
		t.Errorf("LikePrefix = %q", got)
	}
}

// 转义的语义要由数据库来判: 在真库上确认 % _ \ 按字面匹配。
// 阳性对照: 普通关键字照常做包含匹配。无 GEASS_TEST_DB_DSN 时跳过。
func TestLike_数据库按字面匹配(t *testing.T) {
	dsn := os.Getenv("GEASS_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("未设置 GEASS_TEST_DB_DSN, 跳过落库测试")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value, pattern string
		want           bool
	}{
		{"进击的巨人", LikeContains("巨人"), true},
		{"abc", LikeContains("%"), false},
		{"50%off", LikeContains("%"), true},
		{"abc", LikeContains("_"), false},
		{"a_c", LikeContains("_"), true},
		{"axc", LikeContains("a_c"), false},
		{`a\c`, LikeContains(`\`), true},
		{"2024冬", LikePrefix("2024"), true},
		{"2024冬", LikePrefix("20_4"), false},
	} {
		var got bool
		if err := db.Raw("SELECT ? LIKE ?", tc.value, tc.pattern).Scan(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("%q LIKE %q = %v, 期望 %v", tc.value, tc.pattern, got, tc.want)
		}
	}
}
