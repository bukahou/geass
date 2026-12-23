package admin

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/testdb"
)

// 测试里的「现在」: 站点时区 2031-03-10 12:00。
var reportNow = time.Date(2031, 3, 10, 12, 0, 0, 0, siteZone)

const testCDN = "https://cdn.example.invalid"

const (
	userOne = "0x00000000000000000000000000000001"
	userTwo = "0x00000000000000000000000000000002"
)

func openReportDB(t *testing.T, extraTables ...string) (*gorm.DB, *ReportService) {
	t.Helper()
	tables := append([]string{"watch_log", "history", "favorites", "users", "admin_accounts", "user_logins", "media_quality", "media_issues", "admin_operations"}, extraTables...)
	for _, mt := range mediaTables {
		tables = append(tables, mt.Table)
		if mt.TagTable != "" {
			tables = append(tables, mt.TagTable)
		}
	}
	db := testdb.OpenIsolated(t, tables...)
	repo := NewRepository(db)
	svc := NewReportService(repo, NewQualityService(repo, NewWorkService(repo, testCDN)), testCDN)
	svc.now = func() time.Time { return reportNow }
	return db, svc
}

func mustExec(t *testing.T, db *gorm.DB, statements ...string) {
	t.Helper()
	for _, q := range statements {
		if err := db.Exec(q).Error; err != nil {
			t.Fatalf("%s\n%v", q, err)
		}
	}
}

func watchRow(user, mediaType string, mediaID, episode int, startedAt string, seconds int) string {
	return fmt.Sprintf("INSERT INTO watch_log (user_id, media_type, media_id, episode, started_at, seconds) VALUES (%s, '%s', %d, %d, '%s', %d)",
		user, mediaType, mediaID, episode, startedAt, seconds)
}

func animeRow(id int, title, createdAt string) string {
	return fmt.Sprintf("INSERT INTO anime (id, title_cn, description, cover_url, media_folder, release_date, created_at) VALUES (%d, '%s', '简介', '/a/%d.jpg', '/a/%d/', '2020-01-01', '%s')",
		id, title, id, id, createdAt)
}

func overview(t *testing.T, svc *ReportService, types ...string) Overview {
	t.Helper()
	if len(types) == 0 {
		types = []string{"anime", "drama", "movie", "album"}
	}
	o, err := svc.Overview(context.Background(), types)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// 「天」按站点时区切, started_at 存的就是站点时区的墙上时间:
//   - 00:00:00 开始的算当天, 前一秒算前一天;
//   - 跨过零点的一段整段算在开始的那天;
//   - 近 7 天 / 上一个 7 天 / 近 30 天的边界也都在零点, 窗口外与明天的不算。
func TestDB_观看时长_按站点时区切天(t *testing.T) {
	db, svc := openReportDB(t)
	mustExec(t, db,
		watchRow(userOne, "anime", 1, 1, "2031-03-10 00:00:00", 1),       // 今天的第一秒
		watchRow(userOne, "av", 1, 1, "2031-03-10 11:00:00", 2),          // 今天
		watchRow(userOne, "anime", 1, 1, "2031-03-09 23:59:59", 10),      // 昨天的最后一秒, 播到今天也算昨天
		watchRow(userOne, "anime", 1, 1, "2031-03-04 00:00:00", 100),     // 近 7 天的第一天
		watchRow(userOne, "anime", 1, 1, "2031-03-03 23:59:59", 1000),    // 上一个 7 天的最后一天
		watchRow(userOne, "anime", 1, 1, "2031-02-25 00:00:00", 10000),   // 上一个 7 天的第一天
		watchRow(userOne, "anime", 1, 1, "2031-02-24 23:59:59", 100000),  // 只在近 30 天里
		watchRow(userOne, "anime", 1, 1, "2031-02-09 00:00:00", 1000000), // 近 30 天的第一天
		watchRow(userOne, "anime", 1, 1, "2031-02-08 23:59:59", 7),       // 窗口外
		watchRow(userOne, "anime", 1, 1, "2031-03-11 00:00:00", 7),       // 明天
	)
	o := overview(t, svc)
	if o.TodaySeconds != 3 || o.Last7DaysSeconds != 113 || o.Previous7DaysSeconds != 11000 || o.Last30DaysSeconds != 1111113 {
		t.Errorf("今天 / 近 7 / 上一个 7 / 近 30 应为 3 / 113 / 11000 / 1111113, 实际 %d / %d / %d / %d",
			o.TodaySeconds, o.Last7DaysSeconds, o.Previous7DaysSeconds, o.Last30DaysSeconds)
	}
	if len(o.Days) != 30 || o.Days[0].Date != "2031-02-09" || o.Days[29].Date != "2031-03-10" {
		t.Fatalf("应是 02-09 到 03-10 共 30 天 (没人看的也在), 实际 %d 天: %+v", len(o.Days), o.Days)
	}
	if want := map[string]int64{"anime": 1, "av": 2}; !reflect.DeepEqual(o.Days[29].ByType, want) {
		t.Errorf("今天按类型应为 %v, 实际 %v", want, o.Days[29].ByType)
	}
	if want := map[string]int64{"anime": 10}; !reflect.DeepEqual(o.Days[28].ByType, want) {
		t.Errorf("昨天按类型应为 %v, 实际 %v", want, o.Days[28].ByType)
	}
	if o.WatchedDays != 7 {
		t.Errorf("近 30 天里有 7 天有人看, 实际 %d", o.WatchedDays)
	}
}

// 最近观看: 同一天同一人同一部合成一条 (不同集也合), 换一天 / 换一个人 / 换一类都另起一条; 按当天最后一段的时刻倒序。
// 作品已不在片库: 时长照列, 标题不给 (nil), 不编一个。
func TestDB_最近观看_同一天同一人同一部合成一条(t *testing.T) {
	db, svc := openReportDB(t)
	mustExec(t, db,
		"INSERT INTO users (id, username, display_name, status, created_at, updated_at) VALUES ("+userOne+", 'one', '甲', 1, NOW(), NOW()), ("+userTwo+", 'two', '', 1, NOW(), NOW())",
		animeRow(1, "作品一", "2031-01-01 00:00:00"),
		"INSERT INTO av (id, code, title, actress, cover_url, media_folder) VALUES (1, 'X-1', '同编号的另一类', 'a', '', '/av/1/')",
		watchRow(userOne, "anime", 1, 1, "2031-03-10 09:00:00", 60),
		watchRow(userOne, "anime", 1, 2, "2031-03-10 11:00:00", 30),
		watchRow(userTwo, "anime", 1, 1, "2031-03-10 10:00:00", 5),
		watchRow(userOne, "av", 1, 1, "2031-03-10 08:00:00", 4),
		watchRow(userOne, "anime", 1, 2, "2031-03-09 23:59:59", 9),
		watchRow(userOne, "anime", 99, 1, "2031-03-09 08:00:00", 7), // 已不在片库
	)
	type line struct {
		mediaType string
		id        int64
		user      string
		seconds   int64
		last      string
		title     string
		cover     string
	}
	var got []line
	for _, w := range overview(t, svc).RecentWatches {
		title := "<没有>"
		if w.Title != nil {
			title = *w.Title
		}
		got = append(got, line{w.MediaType, w.MediaID, w.UserName, w.Seconds, siteWallTime(w.LastStartedAt), title, w.CoverURL})
	}
	want := []line{
		{"anime", 1, "甲", 90, "2031-03-10 11:00:00", "作品一", testCDN + "/a/1.jpg"},
		{"anime", 1, "two", 5, "2031-03-10 10:00:00", "作品一", testCDN + "/a/1.jpg"},
		{"av", 1, "甲", 4, "2031-03-10 08:00:00", "同编号的另一类", ""},
		{"anime", 1, "甲", 9, "2031-03-09 23:59:59", "作品一", testCDN + "/a/1.jpg"},
		{"anime", 99, "甲", 7, "2031-03-09 08:00:00", "<没有>", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("最近观看不符\n得到 %+v\n期望 %+v", got, want)
	}
}

// 每一类各放一部「全缺」的作品, 只有该统计的项被数到: AV 没有简介列, 音乐没有标签, 音声没有封面与发行日期, 喊麦整部不算。
// 空串与 NULL 都算缺; 阳性对照: 资料齐全的动画一项都不缺。
func TestDB_资料缺口_每条规则(t *testing.T) {
	db, svc := openReportDB(t)
	voice := func(id int, voiceType, desc string) string {
		return fmt.Sprintf("INSERT INTO voice (id, title, voice_type, description, source_md5, audio_fingerprint, media_folder) VALUES (%d, 't', '%s', %s, '%032d', '', '/v/%d/')", id, voiceType, desc, id, id)
	}
	mustExec(t, db,
		animeRow(1, "齐全", "2031-01-01 00:00:00"), "INSERT INTO anime_tags (anime_id, tag_id) VALUES (1, 7)",
		"INSERT INTO anime (id, title_cn, description, cover_url, media_folder) VALUES (2, '全缺', '', '', '/a/2/')",
		"INSERT INTO drama (id, title_cn, cover_url, media_folder) VALUES (1, '全缺', '', '/d/1/')",
		"INSERT INTO movie (id, title_cn, media_folder) VALUES (1, '全缺', '/m/1/')",
		"INSERT INTO av (id, code, title, actress, cover_url, media_folder) VALUES (1, 'X-1', 't', 'a', '', '/av/1/')",
		"INSERT INTO ura_anime (id, title_jp, cover_url, media_folder) VALUES (1, 't', '', '/u/1/')",
		"INSERT INTO threed (id, title, media_folder) VALUES (1, 't', '/t/1/'), (2, 't', '/t/2/')",
		"INSERT INTO clip (id, title, media_folder) VALUES (1, 't', '/c/1/')",
		"INSERT INTO music_album (id, title, primary_artist_id, artist_credit, artist_display, album_type) VALUES (1, 't', 1, '[]', 'x', 'album')",
		voice(1, "audio_drama", "NULL"),
		voice(2, "audio_drama", "'有简介'"), "INSERT INTO voice_tags (voice_id, tag_id) VALUES (2, 7)",
		voice(3, "hanmai", "NULL"),
	)
	got := map[metadataField]map[string]int64{}
	var order []metadataField
	for _, g := range overview(t, svc).Gaps {
		order = append(order, g.Field)
		got[g.Field] = map[string]int64{"合计": g.Total}
		last := int64(1 << 40)
		for _, c := range g.ByType {
			got[g.Field][c.MediaType] = c.Count
			if c.Count > last || c.Count == 0 {
				t.Errorf("%s 应从多到少且不含 0: %+v", g.Field, g.ByType)
			}
			last = c.Count
		}
	}
	want := map[metadataField]map[string]int64{
		fieldTags:        {"合计": 9, "anime": 1, "drama": 1, "movie": 1, "av": 1, "ura_anime": 1, "threed": 2, "clip": 1, "voice": 1},
		fieldDescription: {"合计": 9, "anime": 1, "drama": 1, "movie": 1, "ura_anime": 1, "threed": 2, "clip": 1, "album": 1, "voice": 1},
		fieldReleaseDate: {"合计": 9, "anime": 1, "drama": 1, "movie": 1, "av": 1, "ura_anime": 1, "threed": 2, "clip": 1, "album": 1},
		fieldCover:       {"合计": 9, "anime": 1, "drama": 1, "movie": 1, "av": 1, "ura_anime": 1, "threed": 2, "clip": 1, "album": 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("资料缺口不符\n得到 %v\n期望 %v", got, want)
	}
	if !reflect.DeepEqual(order, metadataFields) {
		t.Errorf("四项应按固定顺序给出, 实际 %v", order)
	}
}

// 本月新增与最近入库时刻: 库里 datetime 的 created_at 是 UTC 墙上时间, drama 是 timestamp (会话时区 +09:00)。
// 站点时区的 3 月从 2031-02-28 15:00:00Z 开始。
func TestDB_片库_本月新增与最近入库按站点时区(t *testing.T) {
	db, svc := openReportDB(t)
	mustExec(t, db,
		animeRow(1, "二月最后一秒", "2031-02-28 14:59:59"),
		animeRow(2, "三月第一秒", "2031-02-28 15:00:00"),
		"INSERT INTO drama (id, title_cn, cover_url, media_folder, created_at) VALUES (1, '二月最后一秒', 'd/1.jpg', '/d/1/', '2031-02-28 23:59:59'), (2, '三月第一秒', 'd/2.jpg', '/d/2/', '2031-03-01 00:00:00')",
		"INSERT INTO favorites (user_id, media_type, media_id) VALUES ("+userOne+", 'anime', 1)",
		"INSERT INTO history (user_id, media_type, media_id, episode) VALUES ("+userOne+", 'anime', 1, 1), ("+userOne+", 'anime', 1, 2), ("+userTwo+", 'anime', 1, 1), ("+userOne+", 'anime', 99, 1)",
		watchRow(userOne, "anime", 1, 1, "2031-01-10 00:00:00", 50), // 近 60 天的第一天
		watchRow(userOne, "anime", 1, 1, "2031-01-09 23:59:59", 7),
	)
	o := overview(t, svc)
	if o.LibraryTotal != 4 || o.AddedThisMonth != 2 {
		t.Errorf("片库 4 部、本月新增 2 部 (动画与剧集各 1), 实际 %d / %d", o.LibraryTotal, o.AddedThisMonth)
	}
	rows := map[string]LibraryType{}
	for _, l := range o.Library {
		rows[l.MediaType] = l
	}
	if len(rows) != len(mediaTables) {
		t.Fatalf("片库表应每类一行共 %d 行, 实际 %d", len(mediaTables), len(rows))
	}
	anime := rows["anime"]
	if anime.Total != 2 || anime.Watched == nil || *anime.Watched != 1 || anime.Favorites != 1 || anime.WatchedSeconds != 50 {
		t.Errorf("动画应为 2 部 / 看过 1 部 (多集多人只算一部, 不在片库的不算) / 收藏 1 / 近 60 天 50 秒, 实际 %+v", anime)
	}
	firstOfMarch := time.Date(2031, 2, 28, 15, 0, 0, 0, time.UTC)
	for _, mt := range []string{"anime", "drama"} {
		if at := rows[mt].LatestAddedAt; at == nil || !at.Equal(firstOfMarch) {
			t.Errorf("%s 最近入库应是 %v, 实际 %v", mt, firstOfMarch, at)
		}
	}
	if album := rows["album"]; album.Watched != nil || album.LatestAddedAt != nil {
		t.Errorf("音乐不记播放历史, 看过应为 nil; 一部都没有时最近入库应为 nil: %+v", album)
	}
	var added []string
	for _, a := range o.RecentAdditions {
		added = append(added, fmt.Sprintf("%s:%d %s %s", a.MediaType, a.ID, a.Title, a.CoverURL))
	}
	want := []string{
		"anime:2 三月第一秒 " + testCDN + "/a/2.jpg", "drama:2 三月第一秒 " + testCDN + "/d/2.jpg",
		"anime:1 二月最后一秒 " + testCDN + "/a/1.jpg", "drama:1 二月最后一秒 " + testCDN + "/d/1.jpg",
	}
	if !reflect.DeepEqual(added, want) {
		t.Errorf("最近入库不符\n得到 %v\n期望 %v", added, want)
	}
}

// 最近入库只列点名的类型; 一个认识的都没有时报错, 不当成「全部类型」。
func TestDB_最近入库_只列点名的类型(t *testing.T) {
	db, svc := openReportDB(t)
	mustExec(t, db,
		animeRow(1, "公开", "2031-03-01 00:00:00"),
		"INSERT INTO av (id, code, title, actress, cover_url, media_folder) VALUES (1, 'X-1', '没点名', 'a', '', '/av/1/')",
	)
	o := overview(t, svc, "anime", "song")
	if len(o.RecentAdditions) != 1 || o.RecentAdditions[0].MediaType != "anime" {
		t.Errorf("只点名了 anime, 实际 %+v", o.RecentAdditions)
	}
	for _, types := range [][]string{nil, {}, {"song"}} {
		if _, err := svc.Overview(context.Background(), types); !errors.Is(err, ErrNoRecentTypes) {
			t.Errorf("点名 %v 应报 ErrNoRecentTypes, 实际 %v", types, err)
		}
	}
}

// 登录失败: 只数近 30 天、只数失败的。
func TestDB_登录失败_近30天(t *testing.T) {
	db, svc := openReportDB(t)
	login := func(at, status string) string {
		return fmt.Sprintf("INSERT INTO user_logins (user_id, login_time, login_status) VALUES (%s, '%s', '%s')", userOne, at, status)
	}
	mustExec(t, db, login("2031-03-10 11:00:00", "失败"), login("2031-02-09 00:00:00", "失败"),
		login("2031-02-08 23:59:59", "失败"), login("2031-03-10 11:00:00", "成功"))
	if got := overview(t, svc).FailedLogins; got != 2 {
		t.Errorf("近 30 天应有 2 次登录失败, 实际 %d", got)
	}
}

// 观看页: 时段按站点时区的钟点累计近 60 天; 进度分布每条播放历史算一条, 从多到少。
func TestDB_观看页_时段与看完程度(t *testing.T) {
	db, svc := openReportDB(t)
	history := func(mediaType string, id int, completed int, progress string) string {
		return fmt.Sprintf("INSERT INTO history (user_id, media_type, media_id, is_completed, progress_percent) VALUES (%s, '%s', %d, %d, %s)", userOne, mediaType, id, completed, progress)
	}
	mustExec(t, db,
		watchRow(userOne, "anime", 1, 1, "2031-03-10 00:00:00", 1),
		watchRow(userOne, "anime", 1, 1, "2031-03-09 23:59:59", 2),
		watchRow(userOne, "av", 1, 1, "2031-01-10 23:00:00", 4),
		watchRow(userOne, "av", 1, 1, "2031-01-09 23:00:00", 8), // 60 天之外
		history("av", 1, 1, "100"),
		history("anime", 1, 1, "95"), history("anime", 2, 0, "50"), history("anime", 3, 0, "49.99"), history("anime", 4, 0, "NULL"),
	)
	r, err := svc.WatchReport(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if r.Days != 30 || len(r.Trend) != 30 || r.TotalSeconds != 3 {
		t.Errorf("默认近 30 天, 共 3 秒; 实际 %d 天 %d 点 %d 秒", r.Days, len(r.Trend), r.TotalSeconds)
	}
	if len(r.Hours) != 24 || r.Hours[0] != (HourSeconds{0, 1}) || r.Hours[23] != (HourSeconds{23, 6}) || r.Hours[12] != (HourSeconds{12, 0}) {
		t.Errorf("时段应固定 24 项, 0 点 1 秒、23 点 6 秒, 实际 %+v", r.Hours)
	}
	want := []CompletionTypeRow{{"anime", 1, 1, 2}, {"av", 1, 0, 0}}
	if !reflect.DeepEqual(r.Completion, want) {
		t.Errorf("看完程度应为 %+v, 实际 %+v", want, r.Completion)
	}
	if long, err := svc.WatchReport(context.Background(), 60); err != nil || len(long.Trend) != 60 || long.TotalSeconds != 7 {
		t.Errorf("近 60 天应有 60 点共 7 秒, 实际 %d 点 %d 秒 (%v)", len(long.Trend), long.TotalSeconds, err)
	}
	for _, days := range []int32{-1, 1, 45, 365} {
		if _, err := svc.WatchReport(context.Background(), days); !errors.Is(err, ErrUnsupportedDays) {
			t.Errorf("%d 天不在可选项里, 应报 ErrUnsupportedDays, 实际 %v", days, err)
		}
	}
}

// 空库: 两页都不报错, 每天 / 每个时段 / 每类 / 四项缺口照样有, 数都是 0。
func TestDB_空库_两页都能出(t *testing.T) {
	_, svc := openReportDB(t)
	o := overview(t, svc)
	if o.Last30DaysSeconds != 0 || o.WatchedDays != 0 || len(o.Days) != 30 || o.LibraryTotal != 0 || len(o.Gaps) != 4 ||
		len(o.Library) != len(mediaTables) || len(o.RecentWatches) != 0 || len(o.RecentAdditions) != 0 || o.FailedLogins != 0 {
		t.Errorf("空库的总览不对: %+v", o)
	}
	for _, g := range o.Gaps {
		if g.Total != 0 || len(g.ByType) != 0 {
			t.Errorf("空库不该有缺口: %+v", g)
		}
	}
	r, err := svc.WatchReport(context.Background(), 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Trend) != 60 || len(r.Hours) != 24 || len(r.Completion) != 0 || r.TotalSeconds != 0 {
		t.Errorf("空库的观看页不对: %+v", r)
	}
}
