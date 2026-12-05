package threed

import (
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
)

// ⭐ 列表 (分页模板 listAndCount) 不取只在详情用的大字段 (shared.DetailOnlyColumns 的 description)。
//
// ⚠️ 只看结果看不出来: 漏了 Omit 时列表照样对、只是每张卡多带一整段简介 (响应变大, 零报错)。
// 阳性对照: 计数那条 SQL 不带 LIMIT, 断言只针对取列表的那条; 列表 SQL 里必须真有 SELECT 列清单。
func TestListAndCount_列表不取简介(t *testing.T) {
	db, sqls := mediatest.CaptureSQL(t)
	r := &repository{db: db}
	if _, _, err := r.listAndCount(db.Model(&Threed{}), 0, 20, "id DESC"); err != nil {
		t.Fatalf("listAndCount 出错: %v", err)
	}
	list := mediatest.ListQuery(t, sqls())
	if strings.Contains(list, "SELECT *") {
		t.Fatalf("列表 SQL 取了全部列 (含 description): %s", list)
	}
	if strings.Contains(list, "description") {
		t.Fatalf("列表 SQL 不该取 description: %s", list)
	}
	if !strings.Contains(list, "`id`") {
		t.Fatalf("列表 SQL 应当列出要取的列 (阳性对照): %s", list)
	}
}
