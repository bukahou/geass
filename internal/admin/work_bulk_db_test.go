package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func saveAll(t *testing.T, svc *WorkEditService, mediaType string, ids []int64, edit BulkEdit) SaveOutcome {
	t.Helper()
	got, err := svc.SaveAll(context.Background(), markActor, mediaType, ids, edit)
	if err != nil {
		t.Fatalf("批量 %+v: %v", edit, err)
	}
	return got
}

// clipLibrary 六部短剧: 出品 1、2 填了 (其中一部是空串以外的旧值), 其余空 (NULL 与空串各半); 标签错开。
func clipLibrary(t *testing.T, db *gorm.DB) {
	t.Helper()
	mustExec(t, db,
		"INSERT INTO clip (id, title, maker, actors, media_folder, updated_at) VALUES (1,'一','旧甲','a','/1/','2030-01-01'),(2,'二','旧乙','a','/2/','2030-01-01'),(3,'三',NULL,'a','/3/','2030-01-01'),(4,'四','','a','/4/','2030-01-01'),(5,'五',NULL,'a','/5/','2030-01-01'),(6,'六',NULL,'a','/6/','2030-01-01')",
		"INSERT INTO tags (id, name, tag_type) VALUES (1,'甲','clip'),(2,'乙','clip'),(3,'丙','clip'),(9,'别类','anime')",
		"INSERT INTO clip_tags (clip_id, tag_id) VALUES (1,1),(2,1),(2,2),(3,2)")
}

func clipState(t *testing.T, db *gorm.DB) string {
	t.Helper()
	var lines []string
	if err := db.Raw("SELECT CONCAT(m.id, ':', COALESCE(m.maker,'∅'), ':', COALESCE((SELECT GROUP_CONCAT(tag_id ORDER BY tag_id) FROM clip_tags x WHERE x.clip_id = m.id),''), ':', DATE_FORMAT(m.updated_at,'%Y')) FROM clip m ORDER BY m.id").Scan(&lines).Error; err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, " ")
}

// 只填空着的 / 连已有的一起盖: 改到的正好是该改的那几部, 更新时间不变, 操作记录每部一条、同一个编号。
func TestDB_批量_填一个字段(t *testing.T) {
	db, svc, _ := openEditDB(t)
	clipLibrary(t, db)
	ids := []int64{5, 1, 3, 4, 2, 1} // 乱序、写重了
	if got := saveAll(t, svc, "clip", ids, BulkEdit{Fill: &FieldFill{Key: "maker", Value: " 新 "}}); got.Changed != 3 || got.Unchanged != 2 {
		t.Errorf("应填 3 部空着的: %+v", got)
	}
	if got := clipState(t, db); got != "1:旧甲:1:2030 2:旧乙:1,2:2030 3:新:2:2030 4:新::2030 5:新::2030 6:∅::2030" {
		t.Errorf("只填空着的之后: %s", got)
	}
	lines := editLines(t, db)
	if len(lines) != 3 || lines[0].Operation != lines[2].Operation || lines[0].Action != "work.bulk_edit" || lines[0].Target != "clip:3" || lines[0].Before != `{"maker": ""}` || lines[0].After != `{"maker": "新"}` {
		t.Errorf("操作记录不对: %+v", lines)
	}
	// 已填的 5 部里有 3 部本来就是这个值
	if got := saveAll(t, svc, "clip", ids, BulkEdit{Fill: &FieldFill{Key: "maker", Value: "新", Overwrite: true, Filled: 5}}); got.Changed != 2 || got.Unchanged != 3 {
		t.Errorf("应盖掉 2 部: %+v", got)
	}
	if got := clipState(t, db); got != "1:新:1:2030 2:新:1,2:2030 3:新:2:2030 4:新::2030 5:新::2030 6:∅::2030" {
		t.Errorf("盖掉之后: %s", got)
	}
}

// 看过表单之后有人填了几部: 要盖掉的比说好的多, 不能照盖。
func TestDB_批量_要盖掉的变多了(t *testing.T) {
	db, svc, _ := openEditDB(t)
	clipLibrary(t, db)
	ids := []int64{1, 2, 3, 4}
	form, err := svc.BulkForm(context.Background(), "clip", ids)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(form.Fields, func(f BulkField) bool { return f.Key == "maker" })
	if form.Fields[i].Filled != 2 {
		t.Fatalf("表单上应写 2 部已经填了, 实际 %d", form.Fields[i].Filled)
	}
	mustExec(t, db, "UPDATE clip SET maker = '别人刚填的', updated_at = updated_at WHERE id = 3")
	before := clipState(t, db)
	_, err = svc.SaveAll(context.Background(), markActor, "clip", ids, BulkEdit{AddTags: []int64{3}, Fill: &FieldFill{Key: "maker", Value: "新", Overwrite: true, Filled: form.Fields[i].Filled}})
	var conflict editConflictError
	if !errors.As(err, &conflict) || err.Error() != "这期间有人改过：现在有 3 部已经填了出品（刚才是 2 部），请再确认一次" {
		t.Errorf("应要求再确认, 实际 %v", err)
	}
	if got := clipState(t, db); got != before || len(editLines(t, db)) != 0 {
		t.Errorf("一部都不该改: %s", got)
	}
}

func TestDB_批量_加去标签(t *testing.T) {
	db, svc, cache := openEditDB(t)
	clipLibrary(t, db)
	if got := saveAll(t, svc, "clip", []int64{1, 2, 3, 4}, BulkEdit{AddTags: []int64{3, 2}, RemoveTags: []int64{1}}); got.Changed != 4 {
		t.Errorf("应改 4 部: %+v", got)
	}
	if got := clipState(t, db); got != "1:旧甲:2,3:2030 2:旧乙:2,3:2030 3:∅:2,3:2030 4::2,3:2030 5:∅::2030 6:∅::2030" {
		t.Errorf("加去之后: %s", got)
	}
	if got := saveAll(t, svc, "clip", []int64{1, 2, 3, 4, 5}, BulkEdit{AddTags: []int64{3}}); got.Changed != 1 || got.Unchanged != 4 || len(editLines(t, db)) != 5 {
		t.Errorf("已经有的不算改: %+v", got)
	}
	if !slices.Equal(cache.purged, []string{"clip", "clip"}) {
		t.Errorf("每次改完清这一类的缓存: %v", cache.purged)
	}
}

// 有一部不成立、或条件写错: 整批不改, 说清为什么。
func TestDB_批量_不成立就整批不改(t *testing.T) {
	db, svc, cache := openEditDB(t)
	clipLibrary(t, db)
	mustExec(t, db, filledWorks["anime"], filledWorks["album"])
	before := clipState(t, db)
	fill := func(key, value string) *FieldFill { return &FieldFill{Key: key, Value: value} }
	many := make([]int64, workEditLimit+1)
	for i := range many {
		many[i] = int64(i + 1)
	}
	for name, tc := range map[string]struct {
		mediaType string
		ids       []int64
		edit      BulkEdit
		want      string
	}{
		"混进不存在的":  {"clip", []int64{1, 404, 2, 405}, BulkEdit{AddTags: []int64{3}}, "一部都没有改：clip:404 不在片库里；clip:405 不在片库里"},
		"编号 0":    {"clip", []int64{1, 0}, BulkEdit{AddTags: []int64{3}}, "一部都没有改：clip:0 不在片库里"},
		"填字段时也点名": {"clip", []int64{1, 404}, BulkEdit{Fill: fill("maker", "新")}, "一部都没有改：clip:404 不在片库里"},
		"别类的标签":   {"clip", []int64{1}, BulkEdit{AddTags: []int64{3, 9}}, "这一类的标签库里没有这个标签: 9"},
		"又加又去":    {"clip", []int64{1}, BulkEdit{AddTags: []int64{3}, RemoveTags: []int64{3}}, "同一个标签不能又加又去: 丙"},
		"标题不能批量填": {"clip", []int64{1}, BulkEdit{Fill: fill("title", "x")}, "标题每部都不一样，不能批量填"},
		"简介不能批量填": {"clip", []int64{1}, BulkEdit{Fill: fill("description", "x")}, "简介每部都不一样，不能批量填"},
		"填空的":     {"clip", []int64{1}, BulkEdit{Fill: fill("maker", " ")}, "没有写出品要填什么"},
		"不能改的列":   {"clip", []int64{1}, BulkEdit{Fill: fill("media_folder", "/x/")}, "这一项不能在这里改: media_folder"},
		"假日期":     {"clip", []int64{1}, BulkEdit{Fill: fill("release_date", "2023-02-29")}, "发行不是一个真实的日期: 2023-02-29"},
		"音乐没有标签":  {"album", []int64{1}, BulkEdit{AddTags: []int64{1}}, "这一类没有标签"},
		"没选要改什么":  {"clip", []int64{1}, BulkEdit{}, "没有要改的"},
		"没选作品":    {"clip", nil, BulkEdit{AddTags: []int64{3}}, "没有选作品"},
		"太多":      {"clip", many, BulkEdit{AddTags: []int64{3}}, "一次最多改 500 部，这次是 501 部"},
		"不认识的类型":  {"song", []int64{1}, BulkEdit{AddTags: []int64{3}}, "不认识的类型: song"},
		"音声一次填太多": {"voice", many[:201], BulkEdit{Fill: fill("series", "系")}, "这一类一次最多给 200 部填字段，这次是 201 部"},
	} {
		_, err := svc.SaveAll(context.Background(), markActor, tc.mediaType, tc.ids, tc.edit)
		var invalid invalidQueryError
		if !errors.As(err, &invalid) || err.Error() != tc.want {
			t.Errorf("%s: 应拒绝并说「%s」, 实际 %v", name, tc.want, err)
		}
	}
	if got := clipState(t, db); got != before || len(editLines(t, db)) != 0 || len(cache.purged) != 0 {
		t.Errorf("什么都不该变: %s", got)
	}
	if _, err := svc.BulkForm(context.Background(), "clip", []int64{1, 404}); err == nil || err.Error() != "clip:404 不在片库里" {
		t.Errorf("表单也要点名: %v", err)
	}
}

// 批量表单: 不含标题与长文, 每项已经填了几部; 标签带「选中的里有几部」。
func TestDB_批量_表单(t *testing.T) {
	db, svc, _ := openEditDB(t)
	clipLibrary(t, db)
	form, err := svc.BulkForm(context.Background(), "clip", []int64{4, 2, 1, 3, 2})
	if err != nil {
		t.Fatal(err)
	}
	var fields []string
	for _, f := range form.Fields {
		fields = append(fields, fmt.Sprintf("%s=%d", f.Key, f.Filled))
	}
	if got := strings.Join(fields, " "); got != "maker=2 actors=4 release_date=0" {
		t.Errorf("字段: %s", got)
	}
	if want := []EditTagRow{{1, "甲", 2, 2}, {2, "乙", 2, 2}, {3, "丙", 0, 0}}; !slices.Equal(form.Tags, want) {
		t.Errorf("标签: %v", form.Tags)
	}
	var titles []string
	for _, w := range form.Samples {
		titles = append(titles, w.Title)
	}
	if form.Count != 4 || !slices.Equal(titles, []string{"四", "二", "一"}) || form.FillLimit != workEditLimit || !form.Taggable {
		t.Errorf("头部: %d 部 %v 上限 %d", form.Count, titles, form.FillLimit)
	}
}

// 上限那么多部一次改完: 语句没有超过数据库的限制。
func TestDB_批量_一次改到上限(t *testing.T) {
	db, svc, _ := openEditDB(t)
	var ids []int64
	var rows []string
	for id := 1; id <= workEditLimit; id++ {
		ids = append(ids, int64(id))
		rows = append(rows, fmt.Sprintf("(%d,'X-%d','标题','某人','','/av/%d/')", id, id, id))
	}
	mustExec(t, db, "INSERT INTO av (id, code, title, actress, cover_url, media_folder) VALUES "+strings.Join(rows, ","), "INSERT INTO tags (id, name, tag_type) VALUES (1,'甲','av'),(2,'乙','av')")
	if got := saveAll(t, svc, "av", ids, BulkEdit{AddTags: []int64{1, 2}, Fill: &FieldFill{Key: "maker", Value: "商"}}); got.Changed != workEditLimit {
		t.Errorf("应改 %d 部: %+v", workEditLimit, got)
	}
	var n int64
	if err := db.Raw("SELECT COUNT(*) FROM av m WHERE maker = '商' AND (SELECT COUNT(*) FROM av_tags x WHERE x.av_id = m.id) = 2").Scan(&n).Error; err != nil || n != workEditLimit || len(editLines(t, db)) != workEditLimit {
		t.Errorf("库里 %d 部, 记录 %d 条 (%v)", n, len(editLines(t, db)), err)
	}
}

// 选中全部 / 逐个补用的清单: 与一页页翻过去的次序完全相同。
func TestDB_作品清单_与翻页同序(t *testing.T) {
	db, works := openWorkDB(t)
	mustExec(t, db, "INSERT INTO tags (id, name, tag_type) VALUES (1,'甲','anime')")
	for _, w := range sampleLibrary() {
		w.tags = nil
		insertSample(t, db, w)
	}
	for _, q := range []WorkQuery{
		{ScopeTypes: allTypes, Sort: sortAddedAt},
		{ScopeTypes: allTypes, Sort: sortWatchedSeconds, Filter: WorkFilter{MissingAny: true}},
		{ScopeTypes: []string{"anime", "movie"}, MediaType: "movie", Sort: sortViewers, Filter: WorkFilter{Missing: fieldDescription}},
	} {
		var want []workRef
		for q.Page = 1; ; q.Page++ {
			page, err := works.ListWorks(context.Background(), q)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range page.Works {
				want = append(want, workRef{w.MediaType, w.ID})
			}
			if q.Page >= page.PageCount {
				break
			}
		}
		q.Page = 0
		got, err := works.Selection(context.Background(), q)
		if err != nil || len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%+v: 得到 %d 部, 翻页 %d 部 (%v)", q, len(got), len(want), err)
		}
	}
	if _, err := works.Selection(context.Background(), WorkQuery{}); err == nil {
		t.Error("没给范围应报错")
	}
}
