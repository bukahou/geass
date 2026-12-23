package admin

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
)

func factLines(facts []WorkFact) string {
	var out []string
	for _, f := range facts {
		out = append(out, f.Label+"="+f.Value)
	}
	return strings.Join(out, " | ")
}

// 每一类填满资料的一部: 副标题、资料各行的叫法与写法 (日期、枚举、单位、只知道到月的日期) 都对。
func TestDB_详情_每一类的副标题与资料(t *testing.T) {
	db, svc := openWorkDB(t)
	for _, tc := range []struct {
		mediaType, insert, subtitle, facts string
	}{
		{"anime", "INSERT INTO anime (id, title_cn, title_jp, title_en, anime_type, studio, director, total_episodes, release_date, season, rating, cover_url, media_folder, created_at) VALUES (1, 't', '日', 'EN', 'Movie', '社', '导', 12, '2014-07-03', '2014夏', 6.8, '', '/a/', '2031-03-01 14:30:00')",
			"社 · 2014 · 12 集", "日文名=日 | 英文名=EN | 形式=剧场版 | 制作公司=社 | 导演=导 | 集数=12 集 | 首播=2014-07-03 | 季度=2014夏 | 站外评分=6.8 | 编号=1 | 入库=2031-03-01 23:30"},
		{"movie", "INSERT INTO movie (id, title_cn, title_original, tagline, director, writers, actors, country, language, runtime, release_date, rating, media_folder, created_at) VALUES (1, 't', 'O', '语', '导', '编', '甲,乙', 'JP', 'ja', 95, '2014-07-03', 7.0, '/m/', '2031-03-01 14:30:00')",
			"导 · 2014", "原名=O | 宣传语=语 | 导演=导 | 编剧=编 | 演员=甲,乙 | 国家 / 地区=日本 | 语言=日语 | 片长=95 分钟 | 上映=2014-07-03 | 站外评分=7.0 | 编号=1 | 入库=2031-03-01 23:30"},
		{"drama", "INSERT INTO drama (id, title_cn, title_original, drama_type, director, actors, country, total_episodes, release_date, end_date, rating, cover_url, media_folder, created_at) VALUES (1, 't', 'O', 'TV', '导', '甲', 'CN', 30, '2014-07-03', '2014-08-01', 8.7, '', '/d/', '2031-03-01 23:30:00')",
			"导 · 2014 · 30 集", "原名=O | 分类=电视剧 | 导演=导 | 演员=甲 | 国家 / 地区=中国 | 集数=30 集 | 首播=2014-07-03 | 完结=2014-08-01 | 站外评分=8.7 | 编号=1 | 入库=2031-03-01 23:30"},
		{"album", "INSERT INTO music_album (id, title, primary_artist_id, artist_credit, artist_display, album_type, category, track_count, release_date, date_precision, created_at) VALUES (1, 't', 1, '[]', '歌手', 'ep', '流行', 5, '2008-05-01', 'month', '2031-03-01 14:30:00')",
			"歌手 · 2008 · 5 首", "歌手=歌手 | 形式=EP | 分类=流行 | 曲目=5 首 | 发行=2008-05 | 编号=1 | 入库=2031-03-01 23:30"},
		{"av", "INSERT INTO av (id, title, code, title_en, actress, maker, label, series, director, release_date, cover_url, media_folder, created_at) VALUES (1, 't', 'X-1', 'EN', '甲', '商', '牌', '系', '导', '2014-07-03', '', '/v/', '2031-03-01 14:30:00')",
			"X-1 · 甲 · 2014", "番号=X-1 | 英文标题=EN | 演员=甲 | 片商=商 | 厂牌=牌 | 系列=系 | 导演=导 | 发行=2014-07-03 | 编号=1 | 入库=2031-03-01 23:30"},
		{"ura_anime", "INSERT INTO ura_anime (id, title_jp, maker, label, series, volume, release_date, dmm_cid, cover_url, media_folder, created_at) VALUES (1, 't', '作', '牌', '系', 2, '2014-07-03', 'cid1', '', '/u/', '2031-03-01 14:30:00')",
			"作 · 2014", "制作=作 | 厂牌=牌 | 系列=系 | 第几卷=2 | 发行=2014-07-03 | FANZA 编号=cid1 | 编号=1 | 入库=2031-03-01 23:30"},
		{"threed", "INSERT INTO threed (id, title, studio, series, volume, total_episodes, release_date, dmm_cid, media_folder, created_at) VALUES (1, 't', '社', '系', 3, 4, '2014-07-03', 'cid2', '/t/', '2031-03-01 14:30:00')",
			"社 · 2014 · 4 集", "社团=社 | 系列=系 | 第几卷=3 | 集数=4 集 | 发行=2014-07-03 | FANZA 编号=cid2 | 编号=1 | 入库=2031-03-01 23:30"},
		{"clip", "INSERT INTO clip (id, title, maker, actors, total_episodes, release_date, media_folder, created_at) VALUES (1, 't', '出', '甲', 1, '2014-07-03', '/c/', '2031-03-01 14:30:00')",
			"出 · 2014", "出品=出 | 演员=甲 | 集数=1 集 | 发行=2014-07-03 | 编号=1 | 入库=2031-03-01 23:30"},
		{"voice", "INSERT INTO voice (id, title, studio, season, series, episode_no, author, voice_type, source_md5, audio_fingerprint, media_folder, created_at) VALUES (1, 't', '方', 2, '系', 7, '作者', 'audio_drama', '0', '', '/v/', '2031-03-01 14:30:00')",
			"作者", "出品方=方 | 第几季=2 | 系列=系 | 第几集=7 | 作者=作者 | 形式=音声剧 | 编号=1 | 入库=2031-03-01 23:30"},
	} {
		mustExec(t, db, tc.insert)
		d, err := svc.GetWork(context.Background(), tc.mediaType, 1)
		if err != nil {
			t.Errorf("%s: %v", tc.mediaType, err)
			continue
		}
		if d.Work.Subtitle != tc.subtitle {
			t.Errorf("%s 副标题: 得到 %q, 期望 %q", tc.mediaType, d.Work.Subtitle, tc.subtitle)
		}
		if got := factLines(d.Facts); got != tc.facts {
			t.Errorf("%s 资料:\n得到 %s\n期望 %s", tc.mediaType, got, tc.facts)
		}
		if d.Taggable != (tc.mediaType != "album") {
			t.Errorf("%s 有没有标签库不对: %v", tc.mediaType, d.Taggable)
		}
	}
	// 只填了标题的一部: 没填的不列, 只剩编号; 库里没有入库时刻也不出错
	mustExec(t, db, "INSERT INTO clip (id, title, media_folder, created_at, total_episodes) VALUES (2, 't', '/c2/', NULL, 0)")
	if d, err := svc.GetWork(context.Background(), "clip", 2); err != nil || factLines(d.Facts) != "编号=2" || d.Work.Subtitle != "" || d.Work.AddedAt != nil {
		t.Errorf("没填的不该列: %+v (%v)", d, err)
	}
}

// 详情里的观看人数 / 收藏 / 时长与列表同一口径, 时长不限天数; 谁看过按「天 × 人」合并; 最近进度取最后看的那一集。
func TestDB_详情_观看与收藏(t *testing.T) {
	db, svc := openWorkDB(t)
	played := func(user string, episode int, at string, completed int, percent string) string {
		return fmt.Sprintf("INSERT INTO history (user_id, media_type, media_id, episode, played_at, is_completed, progress_percent) VALUES (%s, 'anime', 1, %d, '%s', %d, %s)", user, episode, at, completed, percent)
	}
	mustExec(t, db,
		"INSERT INTO users (id, username, display_name, status, created_at, updated_at) VALUES ("+userOne+", 'one', '甲', 1, NOW(), NOW()), ("+userTwo+", 'two', '', 1, NOW(), NOW())",
		animeRow(1, "作品", "2031-01-01 00:00:00"), animeRow(2, "没人看过", "2031-01-01 00:00:00"),
		"INSERT INTO tags (id, name, tag_type) VALUES (1, '甲签', 'anime'), (2, '乙签', 'anime')", "INSERT INTO anime_tags (anime_id, tag_id) VALUES (1, 2), (1, 1)",
		played(userOne, 1, "2031-03-08 10:00:00", 1, "100"), played(userOne, 2, "2031-03-09 23:00:00", 0, "41.6"), played(userTwo, 1, "2031-03-09 09:00:00", 0, "90"),
		"INSERT INTO favorites (user_id, media_type, media_id) VALUES ("+userOne+", 'anime', 1), ("+userTwo+", 'anime', 1), ("+userOne+", 'av', 1)",
		watchRow(userOne, "anime", 1, 1, "2030-06-01 10:00:00", 1000), // 远在 60 天之前
		watchRow(userOne, "anime", 1, 1, "2031-03-09 22:00:00", 20), watchRow(userOne, "anime", 1, 2, "2031-03-09 23:00:00", 40),
		watchRow(userOne, "anime", 1, 2, "2031-03-10 00:00:01", 3), watchRow(userTwo, "anime", 1, 1, "2031-03-09 09:00:00", 5),
		watchRow(userOne, "av", 1, 1, "2031-03-10 09:00:00", 7), watchRow(userOne, "anime", 2000, 1, "2031-03-10 09:00:00", 7),
	)
	d, err := svc.GetWork(context.Background(), "anime", 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Work.ViewerCount == nil || *d.Work.ViewerCount != 2 || d.Work.Favorites != 2 || d.Work.WatchedSeconds != 1068 {
		t.Errorf("应为 2 人看过 / 2 人收藏 / 1068 秒, 实际 %+v", d.Work)
	}
	if want := time.Date(2031, 3, 9, 23, 0, 0, 0, siteZone); d.Work.LastWatchedAt == nil || !d.Work.LastWatchedAt.Equal(want) {
		t.Errorf("最近观看应为 %v, 实际 %v", want, d.Work.LastWatchedAt)
	}
	if d.LastProgress == nil || *d.LastProgress != 42 {
		t.Errorf("最近进度应为最后看的那一集的 42%%, 实际 %v", d.LastProgress)
	}
	var got []string
	for _, w := range d.Watches {
		got = append(got, fmt.Sprintf("%s %d 秒 %d 次 %s", w.UserName, w.Seconds, w.Sessions, siteWallTime(w.LastStartedAt)))
	}
	want := []string{"甲 3 秒 1 次 2031-03-10 00:00:01", "甲 60 秒 2 次 2031-03-09 23:00:00", "two 5 秒 1 次 2031-03-09 09:00:00", "甲 1000 秒 1 次 2030-06-01 10:00:00"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("谁看过\n得到 %v\n期望 %v", got, want)
	}
	if !reflect.DeepEqual(d.Tags, []TagRow{{1, "甲签"}, {2, "乙签"}}) {
		t.Errorf("标签不对: %v", d.Tags)
	}
	page, err := svc.ListWorks(context.Background(), WorkQuery{ScopeTypes: allTypes, Sort: sortAddedAt, Page: 1, Filter: WorkFilter{Keyword: "#1"}})
	if err != nil || len(page.Works) != 1 || !reflect.DeepEqual(page.Works[0], d.Work) {
		t.Errorf("列表那一行与详情头部应完全相同\n列表 %+v\n详情 %+v (%v)", page.Works, d.Work, err)
	}

	unseen, err := svc.GetWork(context.Background(), "anime", 2)
	if err != nil || unseen.LastProgress != nil || unseen.Work.LastWatchedAt != nil || len(unseen.Watches) != 0 || *unseen.Work.ViewerCount != 0 {
		t.Errorf("没人看过的一部: %+v (%v)", unseen, err)
	}
	for _, id := range []int64{3, 0, -1} {
		if _, err := svc.GetWork(context.Background(), "anime", id); !errors.Is(err, ErrWorkNotFound) {
			t.Errorf("编号 %d 不在片库, 应报 ErrWorkNotFound, 实际 %v", id, err)
		}
	}
}

// 音乐不记播放历史: 观看人数是「没有」而不是 0, 按有没有人看过筛时说明没有参与。
func TestDB_作品_音乐不记观看(t *testing.T) {
	db, svc := openWorkDB(t)
	insertSample(t, db, sampleWork{mediaType: "album", id: 1, addedAt: reportNow, favorites: 2})
	insertSample(t, db, sampleWork{mediaType: "anime", id: 1, addedAt: reportNow})
	_, page := listAll(t, svc, WorkQuery{ScopeTypes: []string{"anime", "album"}})
	for _, w := range page.Works {
		if (w.ViewerCount == nil) != (w.MediaType == "album") {
			t.Errorf("%s 的观看人数: %v", w.MediaType, w.ViewerCount)
		}
	}
	if len(page.Unrecorded) != 0 {
		t.Errorf("没按看没看过筛时不用说明: %v", page.Unrecorded)
	}
	no := false
	keys, page := listAll(t, svc, WorkQuery{ScopeTypes: []string{"anime", "album"}, Filter: WorkFilter{Watched: &no}})
	if !reflect.DeepEqual(keys, []string{"anime:1"}) || !reflect.DeepEqual(page.Unrecorded, []string{"album"}) {
		t.Errorf("没人看过: 列出 %v, 没参与 %v", keys, page.Unrecorded)
	}
	if keys, page = listAll(t, svc, WorkQuery{ScopeTypes: []string{"anime", "album"}, MediaType: "album", Filter: WorkFilter{Watched: &no}}); len(keys) != 0 || page.Total != 0 || page.PageCount != 1 {
		t.Errorf("只看音乐再筛没人看过: 列出 %v, %+v", keys, page)
	}
}

// 标签库: 没有作品在用的也列、排最后; 一部作品多条播放历史只算一部; 里番的库在 tag_type = lifan; 别的类的标签不混进来。
func TestDB_标签库(t *testing.T) {
	db, svc := openWorkDB(t)
	mustExec(t, db,
		"INSERT INTO tags (id, name, tag_type) VALUES (1, '没在用', 'lifan'), (2, '两部都没人看', 'lifan'), (3, '两部有人看', 'lifan'), (4, '别的库', 'anime'), (5, '不是里番的库', 'ura_anime')",
	)
	for id := range 3 {
		insertSample(t, db, sampleWork{mediaType: "ura_anime", id: int64(id + 1), addedAt: reportNow})
	}
	mustExec(t, db,
		"INSERT INTO ura_anime_tags (ura_anime_id, tag_id) VALUES (1, 2), (2, 2), (1, 3), (3, 3), (99, 3)", // 99 不在片库
		"INSERT INTO history (user_id, media_type, media_id, episode) VALUES ("+userOne+", 'ura_anime', 3, 1), ("+userOne+", 'ura_anime', 3, 2), ("+userTwo+", 'ura_anime', 3, 1), ("+userOne+", 'anime', 1, 1)",
	)
	lib, err := svc.TagLibrary(context.Background(), "ura_anime")
	if err != nil {
		t.Fatal(err)
	}
	want := []TagUsageRow{{3, "两部有人看", 2, 1, 3}, {2, "两部都没人看", 2, 0, 0}, {1, "没在用", 0, 0, 0}}
	if !reflect.DeepEqual(lib.Tags, want) || lib.InUse != 2 || lib.Unwatched != 1 {
		t.Errorf("标签库\n得到 %+v\n期望 %+v, 在用 2, 没人看过 1", lib, want)
	}
	if want := []string{"anime", "drama", "av", "ura_anime", "movie", "threed", "clip", "voice"}; !reflect.DeepEqual(lib.TaggableTypes, want) {
		t.Errorf("有标签库的类型应为 %v, 实际 %v", want, lib.TaggableTypes)
	}
	// 按标签筛: 要在这一类的库里
	for _, tc := range []struct {
		mediaType string
		tag       int64
		ok        bool
	}{{"ura_anime", 3, true}, {"ura_anime", 1, true}, {"ura_anime", 4, false}, {"ura_anime", 77, false}, {"anime", 3, false}, {"album", 3, false}, {"", 3, false}} {
		p, err := svc.ListWorks(context.Background(), WorkQuery{ScopeTypes: allTypes, MediaType: tc.mediaType, Sort: sortAddedAt, Page: 1, Filter: WorkFilter{TagID: tc.tag}})
		var invalid invalidQueryError
		if tc.ok != (err == nil) || (!tc.ok && !errors.As(err, &invalid)) || (tc.ok && (p.Tag == nil || p.Tag.ID != tc.tag)) {
			t.Errorf("%q 按标签 %d 筛: %+v, %v", tc.mediaType, tc.tag, p.Tag, err)
		}
	}
}

// 空库: 三个接口都能出, 数是 0, 至少一页。
func TestDB_空库_作品与标签(t *testing.T) {
	_, svc := openWorkDB(t)
	total, err := svc.WorksTotal(context.Background())
	if err != nil || total != 0 {
		t.Errorf("总数 %d (%v)", total, err)
	}
	keys, page := listAll(t, svc, WorkQuery{ScopeTypes: allTypes})
	if len(keys) != 0 || page.PageCount != 1 || len(page.TypeCounts) != len(allTypes) {
		t.Errorf("空库的作品页: %v %+v", keys, page)
	}
	if lib, err := svc.TagLibrary(context.Background(), "voice"); err != nil || len(lib.Tags) != 0 || lib.InUse != 0 {
		t.Errorf("空库的标签页: %+v (%v)", lib, err)
	}
}

// 总数与总览的片库总数是同一个。
func TestDB_作品总数与总览一致(t *testing.T) {
	db, svc := openWorkDB(t)
	for _, w := range sampleLibrary() {
		insertSample(t, db, w)
	}
	total, err := svc.WorksTotal(context.Background())
	if err != nil || total != 81 {
		t.Errorf("总数应为 81, 实际 %d (%v)", total, err)
	}
}

// 四个 RPC 都先验权限再碰数据库 (works 为 nil 也不崩)。
func TestWorkAPI_没有权限拒绝(t *testing.T) {
	api := NewAPI(nil, nil, nil, nil, nil)
	ctx := context.Background()
	for _, perms := range []string{"", "content:adult", "content:manage"} {
		calls := map[string]error{}
		_, calls["外壳"] = api.GetConsoleShell(ctx, withPerms(&adminv1.GetConsoleShellRequest{}, perms))
		_, calls["列表"] = api.ListWorks(ctx, withPerms(&adminv1.ListWorksRequest{}, perms))
		_, calls["详情"] = api.GetWork(ctx, withPerms(&adminv1.GetWorkRequest{}, perms))
		_, calls["标签"] = api.GetTagLibrary(ctx, withPerms(&adminv1.GetTagLibraryRequest{}, perms))
		for name, err := range calls {
			if connect.CodeOf(err) != connect.CodePermissionDenied {
				t.Errorf("permissions=%q: %s应拒绝, 实际 %v", perms, name, err)
			}
		}
	}
}

func withPerms[T any](msg *T, perms string) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set(MetadataKeyPermissions, perms)
	return req
}

// 条件写错回 InvalidArgument, 且不碰数据库 (repo 为 nil)。
func TestWorkAPI_条件写错(t *testing.T) {
	api := NewAPI(nil, nil, NewWorkService(nil, testCDN), nil, nil)
	scope := []string{"anime", "movie"}
	for name, in := range map[string]*adminv1.ListWorksRequest{
		"没给范围":     {Page: 1},
		"范围里有不认识的": {Page: 1, ScopeTypes: []string{"anime", "song"}},
		"类型不在范围里":  {Page: 1, ScopeTypes: scope, MediaType: "av"},
		"不认识的类型":   {Page: 1, ScopeTypes: scope, MediaType: "anime' OR 1=1"},
		"页码 0":     {ScopeTypes: scope},
		"页码负数":     {Page: -1, ScopeTypes: scope},
		"两种缺资料都给":  {Page: 1, ScopeTypes: scope, MissingAny: true, Missing: adminv1.MetadataField_METADATA_FIELD_COVER},
		"不认识的资料项":  {Page: 1, ScopeTypes: scope, Missing: 99},
		"不认识的排序":   {Page: 1, ScopeTypes: scope, Sort: 99},
		"标签没配类型":   {Page: 1, ScopeTypes: scope, TagId: 1},
		"搜索词太长":    {Page: 1, ScopeTypes: scope, Keyword: strings.Repeat("a", keywordMaxLength+1)},
	} {
		if _, err := api.ListWorks(context.Background(), withPerms(in, "*")); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应回 InvalidArgument, 实际 %v", name, err)
		}
	}
	for _, mediaType := range []string{"", "song", "album"} {
		if _, err := api.GetTagLibrary(context.Background(), withPerms(&adminv1.GetTagLibraryRequest{MediaType: mediaType}, "*")); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%q 没有标签库, 应回 InvalidArgument, 实际 %v", mediaType, err)
		}
	}
	if _, err := api.GetWork(context.Background(), withPerms(&adminv1.GetWorkRequest{MediaType: "song", MediaId: 1}, "*")); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("不认识的类型应回 InvalidArgument, 实际 %v", err)
	}
	if _, err := api.GetWork(context.Background(), withPerms(&adminv1.GetWorkRequest{MediaType: "anime", MediaId: 0}, "*")); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("编号 0 应回 NotFound, 实际 %v", err)
	}
}

// 每个注册类型都有一份作品页的列; 有标签表的类型都写明了标签库。
func TestWorkProfiles_与注册表对齐(t *testing.T) {
	for _, mt := range mediaTables {
		if _, ok := workProfiles[mt.Type]; !ok {
			t.Errorf("%s 没有 workProfile", mt.Type)
		}
		if (mt.TagTable == "") != (mt.TagType == "") {
			t.Errorf("%s 的标签表与标签库只写了一个: %q / %q", mt.Type, mt.TagTable, mt.TagType)
		}
	}
	if len(workProfiles) != len(mediaTables) {
		t.Errorf("workProfiles 有 %d 类, 注册表有 %d 类", len(workProfiles), len(mediaTables))
	}
}
