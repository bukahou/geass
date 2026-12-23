package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

// staleCache 假的缓存清理: 记下清了哪几类; stale 不为 0 = 清不掉。
type staleCache struct {
	stale  time.Duration
	mu     sync.Mutex
	purged []string
}

func (c *staleCache) RefreshMediaCache(_ context.Context, t mediaTable) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purged = append(c.purged, t.Type)
	return c.stale
}

func openEditDB(t *testing.T) (*gorm.DB, *WorkEditService, *staleCache) {
	t.Helper()
	db, works := openWorkDB(t)
	cache := &staleCache{}
	svc := NewWorkEditService(works.repo, works, cache)
	svc.now = works.now
	return db, svc, cache
}

func editServiceOn(db *gorm.DB) *WorkEditService {
	repo := NewRepository(db)
	return NewWorkEditService(repo, NewWorkService(repo, testCDN), &staleCache{})
}

// wholeRow 一行的全部列, NULL 写成 ∅。改一项时, 其余每一列都要与改前相同。
func wholeRow(t *testing.T, db *gorm.DB, table string, id int64) map[string]string {
	t.Helper()
	row := map[string]any{}
	if err := db.Raw("SELECT * FROM `"+table+"` WHERE id = ?", id).Scan(&row).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for col, v := range row {
		switch v := v.(type) {
		case nil:
			out[col] = "∅"
		case []byte:
			out[col] = string(v)
		case time.Time:
			out[col] = v.Format(wallTimeLayout)
		default:
			out[col] = fmt.Sprint(v)
		}
	}
	return out
}

func diffRows(before, after map[string]string) map[string]string {
	out := map[string]string{}
	for col := range after {
		if before[col] != after[col] {
			out[col] = before[col] + " → " + after[col]
		}
	}
	return out
}

type editLine struct{ Operation, Actor, Action, Target, Before, After, At string }

func editLines(t *testing.T, db *gorm.DB) []editLine {
	t.Helper()
	var out []editLine
	if err := db.Raw("SELECT HEX(operation_id) AS operation, HEX(actor_id) AS actor, action, CONCAT(target_type,':',target_id) AS target, CAST(before_state AS CHAR) AS `before`, CAST(after_state AS CHAR) AS `after`, DATE_FORMAT(created_at,'%Y-%m-%d %H:%i:%s.%f') AS at FROM admin_operations ORDER BY created_at, id").Scan(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// sameJSON 不看键的次序: MySQL 与 TiDB 存 JSON 时排键的规则不同。
func sameJSON(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	if err := errors.Join(json.Unmarshal([]byte(a), &x), json.Unmarshal([]byte(b), &y)); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(x, y)
}

func save(t *testing.T, svc *WorkEditService, ref workRef, edit WorkEdit) SaveOutcome {
	t.Helper()
	got, err := svc.Save(context.Background(), markActor, ref, edit)
	if err != nil {
		t.Fatalf("%s 保存 %+v: %v", ref, edit, err)
	}
	return got
}

func formOf(t *testing.T, svc *WorkEditService, ref workRef) (WorkForm, map[string]string) {
	t.Helper()
	form, err := svc.Form(context.Background(), ref)
	if err != nil {
		t.Fatalf("%s 的表单: %v", ref, err)
	}
	values := map[string]string{}
	for _, f := range form.Fields {
		values[f.Key] = f.Value
	}
	return form, values
}

// filledWorks 九类各一部, 每个能改的字段都填着; 更新时间是很久以前的, 被带着变了看得出来。
var filledWorks = map[string]string{
	"anime":     "INSERT INTO anime (id, title_cn, title_jp, title_en, description, anime_type, studio, director, total_episodes, release_date, season, rating, cover_url, media_folder, created_at, updated_at) VALUES (1, '中', '日', 'EN', '简介', 'Movie', '社', '导', 12, '2014-07-03', '2014夏', 6.8, '/c.jpg', '/a/', '2030-03-01 14:30:00', '2030-04-01 14:30:00')",
	"movie":     "INSERT INTO movie (id, title_cn, title_original, description, tagline, director, writers, actors, country, language, runtime, release_date, rating, tmdb_id, media_folder, created_at, updated_at) VALUES (1, '中', 'O', '简介', '语', '导', '编', '甲,乙', 'GB,US', 'en', 95, '2014-07-03', 7.0, 42, '/m/', '2030-03-01 14:30:00', '2030-04-01 14:30:00')",
	"drama":     "INSERT INTO drama (id, title_cn, title_original, description, drama_type, director, actors, country, total_episodes, release_date, end_date, rating, tmdb_id, season_number, cover_url, media_folder, created_at, updated_at) VALUES (1, '中', 'O', '简介', 'TV', '导', '甲', 'CN', 30, '2014-07-03', '2014-08-01', 8.7, 42, 1, '', '/d/', '2030-03-01 23:30:00', '2030-04-01 23:30:00')",
	"album":     "INSERT INTO music_album (id, title, primary_artist_id, artist_credit, artist_display, album_type, category, description, track_count, release_date, date_precision, created_at, updated_at) VALUES (1, '辑', 1, '[]', '歌手', 'ep', '流行', '简介', 5, '2008-05-01', 'month', '2030-03-01 14:30:00', '2030-04-01 14:30:00')",
	"av":        "INSERT INTO av (id, title, code, dmm_cid, title_en, actress, maker, label, series, director, release_date, cover_url, media_folder, created_at, updated_at) VALUES (1, '题', 'X-1', 'x00001', 'EN', '甲', '商', '牌', '系', '导', '2014-07-03', '', '/v/', '2030-03-01 14:30:00', '2030-04-01 14:30:00')",
	"ura_anime": "INSERT INTO ura_anime (id, title_jp, description, maker, label, series, volume, release_date, dmm_cid, dmm_maker_id, cover_url, media_folder, created_at, updated_at) VALUES (1, '题', '简介', '作', '牌', '系', 2, '2014-07-03', 'cid1', '77', '', '/u/', '2030-03-01 14:30:00', '2030-04-01 14:30:00')",
	"threed":    "INSERT INTO threed (id, title, description, studio, series, volume, total_episodes, release_date, dmm_cid, media_folder, created_at, updated_at) VALUES (1, '题', '简介', '社', '系', 3, 4, '2014-07-03', 'cid2', '/t/', '2030-03-01 14:30:00', '2030-04-01 14:30:00')",
	"clip":      "INSERT INTO clip (id, title, description, maker, actors, total_episodes, release_date, media_folder, created_at, updated_at) VALUES (1, '题', '简介', '出', '甲', 1, '2014-07-03', '/c/', '2030-03-01 14:30:00', '2030-04-01 14:30:00')",
	"voice":     "INSERT INTO voice (id, title, description, description_source, studio, season, series, episode_no, author, voice_type, source_md5, audio_fingerprint, media_folder, created_at, updated_at) VALUES (1, '题', '简介', 'ai', '方', 2, '系', 7, '作者', 'audio_drama', '0', 'AAAA', '/v/', '2030-03-01 14:30:00', '2030-04-01 14:30:00')",
}

// newValue 给一个字段编一个新值, 与 filledWorks 里的都不同。
func newValue(f workField) string {
	switch f.Kind {
	case kindDate, kindPartialDate:
		return "2015-12-31"
	case kindNumber:
		return "9"
	case kindOption:
		return f.Options[len(f.Options)-1].Value
	case kindOptionList:
		return "JP,CN"
	case kindNames:
		return "丙,丁"
	}
	if f.Key == "season" {
		return "2015冬"
	}
	return "新的 " + f.Key + ` "引号' %_\ 🎬`
}

// 九类的每一个字段: 改成新值 → 清空 (能空的) → 改回原样。每一步只动这个字段的列 (专辑日期连着精度, 音声简介连着来源),
// 其余的列一个都不变 —— 包括「任何修改都自动更新」的 updated_at; 最后整行与改之前相同。
func TestDB_改资料_每一类的每个字段(t *testing.T) {
	db, svc, cache := openEditDB(t)
	extra := map[string]string{"album.release_date": "date_precision", "voice.description": "description_source"}
	for _, table := range mediaTables {
		mustExec(t, db, filledWorks[table.Type])
		ref := workRef{table.Type, 1}
		original := wholeRow(t, db, table.Table, 1)
		_, values := formOf(t, svc, ref)
		for _, f := range table.editRule().Fields {
			name := table.Type + "." + f.Key
			old := values[f.Key]
			if old == "" {
				t.Fatalf("%s: 造的数据没填这一项", name)
			}
			steps := []string{newValue(f), "", old}
			if f.Required {
				steps = []string{newValue(f), old}
			}
			from := old
			for _, to := range steps {
				before := wholeRow(t, db, table.Table, 1)
				if got := save(t, svc, ref, WorkEdit{Changes: []FieldChange{{f.Key, from, to}}}); got.Changed != 1 || got.Unchanged != 0 {
					t.Errorf("%s → %q: 应改 1 部, 实际 %+v", name, to, got)
				}
				changed := diffRows(before, wholeRow(t, db, table.Table, 1))
				if _, ok := changed[f.Key]; !ok {
					t.Errorf("%s → %q: 列没有变", name, to)
				}
				delete(changed, f.Key)
				delete(changed, extra[name])
				if len(changed) > 0 {
					t.Errorf("%s → %q: 不该动别的列 %v", name, to, changed)
				}
				if to == "" && wholeRow(t, db, table.Table, 1)[f.Key] != "∅" {
					t.Errorf("%s: 清空应写 NULL", name)
				}
				if _, now := formOf(t, svc, ref); now[f.Key] != to {
					t.Errorf("%s: 存了 %q, 读回来是 %q", name, to, now[f.Key])
				}
				from = to
			}
		}
		want := original
		if table.Type == "voice" { // 在后台改过一遍的简介就是人写的
			want = maps.Clone(original)
			want["description_source"] = "manual"
		}
		if diff := diffRows(want, wholeRow(t, db, table.Table, 1)); len(diff) > 0 {
			t.Errorf("%s 改回原样之后还有差别: %v", table.Type, diff)
		}
	}
	if !slices.Contains(cache.purged, "anime") {
		t.Error("保存后应清这一类的缓存")
	}
}

// 一次改几项、加去标签: 只记改到的; 已经有的标签、本来没有的标签不算改。
func TestDB_改资料_一次改几项(t *testing.T) {
	db, svc, _ := openEditDB(t)
	mustExec(t, db, filledWorks["anime"],
		"INSERT INTO tags (id, name, tag_type) VALUES (1,'甲','anime'),(2,'乙','anime'),(3,'丙','anime'),(9,'别类','movie')",
		"INSERT INTO anime_tags (anime_id, tag_id) VALUES (1,1),(1,2)")
	ref := workRef{"anime", 1}
	edit := WorkEdit{
		Changes: []FieldChange{{"studio", "社", " 新社 "}, {"director", "导", "导"}, {"title_en", "EN", ""}},
		AddTags: []int64{3, 2}, RemoveTags: []int64{1},
	}
	if got := save(t, svc, ref, edit); got.Changed != 1 {
		t.Fatalf("应改 1 部: %+v", got)
	}
	form, values := formOf(t, svc, ref)
	if values["studio"] != "新社" || values["title_en"] != "" || values["director"] != "导" || !slices.Equal(form.TagIDs, []int64{2, 3}) {
		t.Errorf("存成了 %v %v", values, form.TagIDs)
	}
	lines := editLines(t, db)
	if len(lines) != 1 || lines[0].Action != "work.edit" || lines[0].Target != "anime:1" || lines[0].Actor != "00000000000000000000000000000001" {
		t.Fatalf("操作记录不对: %+v", lines)
	}
	const before = `{"tags": [{"id": 1, "name": "甲"}, {"id": 2, "name": "乙"}], "studio": "社", "title_en": "EN"}`
	const after = `{"tags": [{"id": 2, "name": "乙"}, {"id": 3, "name": "丙"}], "studio": "新社", "title_en": ""}`
	if !sameJSON(t, lines[0].Before, before) || !sameJSON(t, lines[0].After, after) {
		t.Errorf("改前改后应只写改到的\n改前 %s\n改后 %s", lines[0].Before, lines[0].After)
	}
	// 再存一遍同样的: 什么都没变, 不留记录
	again := WorkEdit{Changes: []FieldChange{{"studio", "新社", "新社 "}}, AddTags: []int64{3}, RemoveTags: []int64{1}}
	if got := save(t, svc, ref, again); got.Changed != 0 || got.Unchanged != 1 || len(editLines(t, db)) != 1 {
		t.Errorf("没有变化不该算改: %+v", got)
	}
}

// 写错的一项都不存: 不能改的列、写了两遍、清空必填、标签不在这一类、同一个标签又加又去、什么都没给。
func TestDB_改资料_写错的整个拒绝(t *testing.T) {
	db, svc, cache := openEditDB(t)
	mustExec(t, db, filledWorks["anime"], filledWorks["album"], "INSERT INTO tags (id, name, tag_type) VALUES (1,'甲','anime'),(9,'别类','movie')")
	good := FieldChange{"studio", "社", "新社"}
	before, album := wholeRow(t, db, "anime", 1), wholeRow(t, db, "music_album", 1)
	for name, tc := range map[string]struct {
		ref  workRef
		edit WorkEdit
		want string
	}{
		"存放位置":     {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good, {"media_folder", "/a/", "/b/"}}}, "这一项不能在这里改: media_folder"},
		"封面":       {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good, {"cover_url", "/c.jpg", ""}}}, "这一项不能在这里改: cover_url"},
		"没有的列":     {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good, {"x` = 1; --", "", "1"}}}, "这一项不能在这里改: x` = 1; --"},
		"写了两遍":     {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good, good}}, "制作公司写了两遍"},
		"清空标题":     {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good, {"title_cn", "中", " "}}}, "中文名不能空着"},
		"假日期":      {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good, {"release_date", "2014-07-03", "2014-02-30"}}}, "首播不是一个真实的日期: 2014-02-30"},
		"别类的标签":    {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good}, AddTags: []int64{1, 9}}, "这一类的标签库里没有这个标签: 9"},
		"去掉别类的标签":  {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good}, RemoveTags: []int64{9}}, "这一类的标签库里没有这个标签: 9"},
		"又加又去":     {workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{good}, AddTags: []int64{1}, RemoveTags: []int64{1}}, "同一个标签不能又加又去: 甲"},
		"音乐没有标签":   {workRef{"album", 1}, WorkEdit{Changes: []FieldChange{{"category", "流行", "古风"}}, AddTags: []int64{1}}, "这一类没有标签"},
		"什么都没给":    {workRef{"anime", 1}, WorkEdit{}, "没有要改的"},
		"不认识的类型":   {workRef{"song", 1}, WorkEdit{Changes: []FieldChange{good}}, "不认识的类型: song"},
		"歌手不能在这里改": {workRef{"album", 1}, WorkEdit{Changes: []FieldChange{{"artist_display", "歌手", "别人"}}}, "这一项不能在这里改: artist_display"},
	} {
		_, err := svc.Save(context.Background(), markActor, tc.ref, tc.edit)
		var invalid invalidQueryError
		if !errors.As(err, &invalid) || err.Error() != tc.want {
			t.Errorf("%s: 应拒绝并说「%s」, 实际 %v", name, tc.want, err)
		}
	}
	if _, err := svc.Save(context.Background(), markActor, workRef{"anime", 404}, WorkEdit{Changes: []FieldChange{good}}); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("不在片库应报 ErrWorkNotFound, 实际 %v", err)
	}
	if diff := diffRows(before, wholeRow(t, db, "anime", 1)); len(diff) > 0 {
		t.Errorf("一项都不该存: %v", diff)
	}
	if diff := diffRows(album, wholeRow(t, db, "music_album", 1)); len(diff) > 0 || len(editLines(t, db)) != 0 || len(cache.purged) != 0 {
		t.Errorf("不该留下任何痕迹: %v %v %v", diff, editLines(t, db), cache.purged)
	}
}

// 有字段被别人改过: 整个不存, 说清是哪几项、现在是什么; 别人恰好改成了同一个值不算冲突。
func TestDB_改资料_被别人改过(t *testing.T) {
	db, svc, _ := openEditDB(t)
	mustExec(t, db, filledWorks["movie"])
	ref := workRef{"movie", 1}
	save(t, svc, ref, WorkEdit{Changes: []FieldChange{{"country", "GB,US", "JP"}, {"director", "导", "新导"}, {"tagline", "语", ""}}})
	_, err := svc.Save(context.Background(), otherActor, ref, WorkEdit{Changes: []FieldChange{
		{"country", "GB,US", "FR"}, {"tagline", "语", "我写的"}, {"director", "导", "新导"}, {"language", "en", "ja"},
	}})
	var conflict editConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("应报被别人改过, 实际 %v", err)
	}
	var got []string
	for _, it := range conflict.Items {
		got = append(got, it.Field.Key+"="+it.Current+"/"+it.Field.display(it.Current))
	}
	if !slices.Equal(got, []string{"country=JP/日本", "tagline=/"}) {
		t.Errorf("应点出地区与宣传语两项, 实际 %v", got)
	}
	if err.Error() != "有 2 项刚被改过：国家 / 地区、宣传语" {
		t.Errorf("说法不对: %s", err)
	}
	if _, values := formOf(t, svc, ref); values["language"] != "en" || values["country"] != "JP" {
		t.Errorf("有一项不成立就一项都不存: %v", values)
	}
	// 以现在的值为准再存一次就行
	save(t, svc, ref, WorkEdit{Changes: []FieldChange{{"country", "JP", "FR"}, {"tagline", "", "我写的"}}})
	if _, values := formOf(t, svc, ref); values["country"] != "FR" || values["tagline"] != "我写的" {
		t.Errorf("以现在的值为准应能存: %v", values)
	}
}

// 电影的中文名不能重: 报清楚, 不是内部错误; 只差大小写的算两个名字。
func TestDB_改资料_电影撞名(t *testing.T) {
	db, svc, _ := openEditDB(t)
	mustExec(t, db, filledWorks["movie"], "INSERT INTO movie (id, title_cn, media_folder) VALUES (2, 'Her', '/m2/')")
	_, err := svc.Save(context.Background(), markActor, workRef{"movie", 1}, WorkEdit{Changes: []FieldChange{{"title_cn", "中", "Her"}, {"tagline", "语", "x"}}})
	var taken nameTakenError
	if !errors.As(err, &taken) || err.Error() != "已经有同名的电影：Her" {
		t.Fatalf("应说已经有同名的电影, 实际 %v", err)
	}
	if _, values := formOf(t, svc, workRef{"movie", 1}); values["title_cn"] != "中" || values["tagline"] != "语" || len(editLines(t, db)) != 0 {
		t.Errorf("应整个回滚: %v", values)
	}
	save(t, svc, workRef{"movie", 1}, WorkEdit{Changes: []FieldChange{{"title_cn", "中", "her"}}})
	save(t, svc, workRef{"movie", 1}, WorkEdit{Changes: []FieldChange{{"title_cn", "her", "HER"}}}) // 只改大小写也算改
}

// 资料与操作记录同进同退; 只能读的账号报清楚。
func TestDB_改资料_写不进去(t *testing.T) {
	db, svc, cache := openEditDB(t)
	mustExec(t, db, filledWorks["anime"], "INSERT INTO tags (id, name, tag_type) VALUES (1,'甲','anime')")
	before := wholeRow(t, db, "anime", 1)
	ref, edit := workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{{"studio", "社", "新社"}}, AddTags: []int64{1}}

	const user, password = "geass_test_editor", "reader-only"
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, "DROP USER IF EXISTS "+user, "CREATE USER "+user+" IDENTIFIED BY '"+password+"'", "GRANT SELECT ON `"+name+"`.* TO "+user)
	t.Cleanup(func() { mustExec(t, db, "DROP USER IF EXISTS "+user) })
	reader := editServiceOn(openSameDB(t, db, user, password))
	formOf(t, reader, ref) // 对照: 只读账号看得了表单
	if _, err := reader.Save(context.Background(), markActor, ref, edit); !errors.Is(err, ErrWriteDenied) {
		t.Errorf("应报没有写权限, 实际 %v", err)
	}
	if _, err := reader.SaveAll(context.Background(), markActor, "anime", []int64{1}, BulkEdit{AddTags: []int64{1}}); !errors.Is(err, ErrWriteDenied) {
		t.Errorf("批量也应报没有写权限, 实际 %v", err)
	}

	mustExec(t, db, "DROP TABLE admin_operations")
	if _, err := svc.Save(context.Background(), markActor, ref, edit); err == nil {
		t.Error("记不了操作就不该成功")
	}
	if _, err := svc.SaveAll(context.Background(), markActor, "anime", []int64{1}, BulkEdit{AddTags: []int64{1}, Fill: &FieldFill{Key: "studio", Value: "批", Overwrite: true, Filled: 1}}); err == nil {
		t.Error("批量记不了操作也不该成功")
	}
	if diff := diffRows(before, wholeRow(t, db, "anime", 1)); len(diff) > 0 {
		t.Errorf("资料应一起回滚: %v", diff)
	}
	var tags int64
	if err := db.Raw("SELECT COUNT(*) FROM anime_tags").Scan(&tags).Error; err != nil || tags != 0 || len(cache.purged) != 0 {
		t.Errorf("标签应一起回滚, 缓存不该清: %d 条 %v %v", tags, cache.purged, err)
	}
}

// 缓存清不掉: 资料已经存上了, 照实说主站多久以后才更新。
func TestDB_改资料_缓存清不掉(t *testing.T) {
	db, svc, cache := openEditDB(t)
	mustExec(t, db, filledWorks["anime"])
	cache.stale = 12 * time.Hour
	if got := save(t, svc, workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{{"studio", "社", "新社"}}}); got != (SaveOutcome{Changed: 1, StaleFor: 12 * time.Hour}) {
		t.Errorf("应已保存并带上多久以后更新: %+v", got)
	}
	if _, values := formOf(t, svc, workRef{"anime", 1}); values["studio"] != "新社" {
		t.Errorf("资料应已存上: %v", values)
	}
	if got := save(t, svc, workRef{"anime", 1}, WorkEdit{Changes: []FieldChange{{"studio", "新社", "新社"}}}); got.StaleFor != 0 || len(cache.purged) != 1 {
		t.Errorf("没有变化时不用清缓存: %+v %v", got, cache.purged)
	}
}

// 表单: 每个字段的现值与缺不缺、片库里在用的值 (多的在前)、整个标签库 (没人用的也在)、不能改的说明。
func TestDB_改资料_表单(t *testing.T) {
	db, svc, _ := openEditDB(t)
	mustExec(t, db,
		"INSERT INTO anime (id, title_cn, description, studio, director, cover_url, media_folder, release_date) VALUES (1,'一','','甲社','','','/1/',NULL),(2,'二','简介','乙社',NULL,'','/2/','2020-01-01'),(3,'三','简介','乙社','某导','','/3/','2020-01-01')",
		"INSERT INTO tags (id, name, tag_type) VALUES (1,'少的','anime'),(2,'多的','anime'),(3,'没人用','anime'),(9,'别类','movie')",
		"INSERT INTO anime_tags (anime_id, tag_id) VALUES (1,1),(2,2),(3,2)")
	form, _ := formOf(t, svc, workRef{"anime", 1})
	var missing []string
	suggestions := map[string][]string{}
	for _, f := range form.Fields {
		if f.Missing {
			missing = append(missing, f.Key)
		}
		if f.Suggest {
			suggestions[f.Key] = f.Suggestions
		}
	}
	if !slices.Equal(missing, []string{"description", "release_date"}) {
		t.Errorf("缺的应是简介与首播, 实际 %v", missing)
	}
	if want := map[string][]string{"studio": {"乙社", "甲社"}, "director": {"某导"}, "season": nil}; !reflect.DeepEqual(suggestions, want) {
		t.Errorf("常用值\n得到 %v\n期望 %v", suggestions, want)
	}
	if want := []EditTagRow{{2, "多的", 2, 0}, {1, "少的", 1, 1}, {3, "没人用", 0, 0}}; !reflect.DeepEqual(form.Tags, want) {
		t.Errorf("标签库\n得到 %v\n期望 %v", form.Tags, want)
	}
	if !form.Taggable || !slices.Equal(form.TagIDs, []int64{1}) || !strings.HasPrefix(form.Note, "存放位置不能在这里改") || form.Work.Title != "一" {
		t.Errorf("表单不对: %+v", form)
	}
	mustExec(t, db, filledWorks["album"], filledWorks["voice"])
	if album, values := formOf(t, svc, workRef{"album", 1}); album.Taggable || album.Tags != nil || values["release_date"] != "2008-05" {
		t.Errorf("音乐没有标签, 只知道到月的日期不补日: %+v", values)
	}
	mustExec(t, db, "UPDATE voice SET voice_type = 'hanmai', description = NULL WHERE id = 1")
	voice, _ := formOf(t, svc, workRef{"voice", 1})
	for _, f := range voice.Fields {
		if f.Missing {
			t.Errorf("喊麦不算缺 %s", f.Key)
		}
	}
	if _, err := svc.Form(context.Background(), workRef{"anime", 404}); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("不在片库: %v", err)
	}
}
