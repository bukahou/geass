package admin

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 登记表的每一类: 能改的字段与作品详情要有, 看画质的在画质表与标记表的枚举列里要存得下。
// 登记表有没有漏掉哪一类, 由 internal/mediatype 的 usage_test 核对。
func TestRegisteredTypesAreComplete(t *testing.T) {
	text, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	enumOf := func(table string) string {
		m := regexp.MustCompile("(?s)CREATE TABLE[^`]*`" + table + "`.*?`media_type` enum\\(([^)]*)\\)").FindStringSubmatch(string(text))
		if m == nil {
			t.Fatalf("schema.sql 里没有找到 %s 的 media_type 枚举列", table)
		}
		return m[1]
	}
	measured, marked := enumOf("media_quality"), enumOf("media_issues")
	for _, table := range mediaTables {
		if _, ok := workEditRules[table.Type]; !ok {
			t.Errorf("%s 没有写能改哪些字段", table.Type)
		}
		if _, ok := workProfiles[table.Type]; !ok {
			t.Errorf("%s 没有写作品详情", table.Type)
		}
		quoted := "'" + table.Type + "'"
		if table.Quality.Kind == qualityVideo && !strings.Contains(measured, quoted) {
			t.Errorf("%s 看视频画质, 而 media_quality 存不下它", table.Type)
		}
		if table.Quality.Kind != qualityNone && !strings.Contains(marked, quoted) {
			t.Errorf("%s 能标记画质, 而 media_issues 存不下它", table.Type)
		}
	}
}
