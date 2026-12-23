package admin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func openWorkDB(t *testing.T) (*gorm.DB, *WorkService) {
	t.Helper()
	db, reports := openReportDB(t, "tags", "music_artist")
	svc := NewWorkService(reports.repo, testCDN)
	svc.now = reports.now
	binaryMovieTable(t, db)
	return db, svc
}

// binaryMovieTable 把 movie 表换成区分大小写的排序规则 —— 实际库里就是这样, 而 schema.sql 没写排序规则、跟着测试库的默认走。
// 不换的话, 「各表排序规则不同」带来的两种毛病 (合并报错、电影搜索分大小写) 测不出来。
func binaryMovieTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	var name, ddl string
	if err := db.Raw("SHOW CREATE TABLE movie").Row().Scan(&name, &ddl); err != nil {
		t.Fatal(err)
	}
	binary := strings.ReplaceAll(ddl, "utf8mb4_general_ci", "utf8mb4_bin")
	if binary == ddl {
		t.Fatalf("建表语句里没有要换的排序规则:\n%s", ddl)
	}
	mustExec(t, db, "DROP TABLE movie", binary)
}

var allTypes = []string{"anime", "drama", "av", "ura_anime", "movie", "threed", "clip", "album", "voice"}

// sampleWork 造数用的一部作品; 期望值全部从它推出, 不看被测代码怎么写 SQL。
type sampleWork struct {
	mediaType string
	id        int64
	addedAt   time.Time
	tags      []int64
	desc      string
	dated     bool
	cover     string
	hanmai    bool
	viewers   int
	favorites int
	seconds   int64
	playedAt  time.Time
}

func (w sampleWork) key() string { return fmt.Sprintf("%s:%d", w.mediaType, w.id) }

// lacks 这部作品算不算缺这一项 —— 口径照约定写: AV 没有简介, 音乐没有标签, 音声没有封面与日期, 喊麦整部不算。
func (w sampleWork) lacks(f metadataField) bool {
	if w.hanmai {
		return false
	}
	switch f {
	case fieldTags:
		return w.mediaType != "album" && len(w.tags) == 0
	case fieldDescription:
		return w.mediaType != "av" && w.desc == ""
	case fieldReleaseDate:
		return w.mediaType != "voice" && !w.dated
	case fieldCover:
		return w.mediaType != "voice" && w.cover == ""
	}
	panic(f)
}

// insertSample 只写筛选与排序用得到的列, 其余必填列给占位值。created_at: drama 存时刻本身, 其余存 UTC 墙上时间。
func insertSample(t *testing.T, db *gorm.DB, w sampleWork) {
	t.Helper()
	table, err := lookupMediaTable(w.mediaType)
	if err != nil {
		t.Fatal(err)
	}
	added := w.addedAt.UTC().Format(wallTimeLayout)
	if w.mediaType == "drama" {
		added = w.addedAt.In(siteZone).Format(wallTimeLayout)
	}
	cols := map[string]any{"id": w.id, table.TitleCol: "标题 " + w.key(), "created_at": added}
	if w.mediaType != "album" {
		cols["media_folder"] = "/" + w.key() + "/"
	}
	switch w.mediaType {
	case "av":
		cols["code"], cols["actress"] = "X-"+fmt.Sprint(w.id), "某人"
	case "album":
		cols["primary_artist_id"], cols["artist_credit"], cols["artist_display"], cols["album_type"] = 1, "[]", "某人", "album"
	case "voice":
		cols["voice_type"], cols["source_md5"], cols["audio_fingerprint"] = "audio_drama", fmt.Sprintf("%032d", w.id), ""
		if w.hanmai {
			cols["voice_type"] = "hanmai"
		}
	}
	if table.DescCol != "" {
		cols[table.DescCol] = w.desc
	}
	if w.dated {
		cols["release_date"] = "2020-05-01"
	}
	if table.CoverCol != "" {
		cols[table.CoverCol] = w.cover
	}
	if err := db.Table(table.Table).Create(cols).Error; err != nil {
		t.Fatalf("%s: %v", w.key(), err)
	}
	for _, tag := range w.tags {
		mustExec(t, db, fmt.Sprintf("INSERT INTO %s (%s, tag_id) VALUES (%d, %d)", table.TagTable, table.TagFK, w.id, tag))
	}
	for i := range w.viewers {
		user := fmt.Sprintf("0x%032x", i+1)
		mustExec(t, db, fmt.Sprintf("INSERT INTO history (user_id, media_type, media_id, episode, played_at) VALUES (%s, '%s', %d, 1, '%s')",
			user, w.mediaType, w.id, w.playedAt.Add(-time.Duration(i)*time.Hour).In(siteZone).Format(wallTimeLayout)))
	}
	for i := range w.favorites {
		mustExec(t, db, fmt.Sprintf("INSERT INTO favorites (user_id, media_type, media_id) VALUES (0x%032x, '%s', %d)", i+1, w.mediaType, w.id))
	}
	if w.seconds > 0 { // 拆成两段, 其中一段远在 60 天之前
		mustExec(t, db, watchRow(userOne, w.mediaType, int(w.id), 1, "2029-01-01 00:00:00", int(w.seconds-1)), watchRow(userTwo, w.mediaType, int(w.id), 2, "2031-03-09 00:00:00", 1))
	}
}

// sampleLibrary 九类各若干部, 各项属性按编号错开; 同值很多, 好让翻页的次序问题露出来。
func sampleLibrary() []sampleWork {
	base := time.Date(2031, 3, 1, 14, 30, 0, 0, time.UTC) // 站点时区 23:30: 换算漏了会差出一天
	var out []sampleWork
	for ti, mediaType := range allTypes {
		for i := range 9 {
			w := sampleWork{mediaType: mediaType, id: int64(i + 1), addedAt: base.Add(time.Duration(i/3*60+ti%2) * time.Minute)}
			if i%2 == 0 {
				w.desc = "简介"
			}
			w.dated = i%3 != 0 && mediaType != "voice"
			if i%4 != 0 {
				w.cover = fmt.Sprintf("/%s/%d.jpg", mediaType, i)
			}
			if mediaType != "album" {
				if i%3 != 1 {
					w.tags = []int64{int64(ti*10 + 1)}
				}
				if i%5 == 0 {
					w.tags = append(w.tags, int64(ti*10+2))
				}
				w.viewers = []int{0, 0, 1, 2}[(i+ti)%4]
				if w.viewers > 0 {
					w.seconds = int64(30 * (i%3 + 1))
					w.playedAt = base.Add(time.Duration(i%2*24) * time.Hour)
				}
			}
			w.hanmai = mediaType == "voice" && i >= 6
			w.favorites = i % 3
			out = append(out, w)
		}
	}
	return out
}

// listAll 把所有页翻完。
func listAll(t *testing.T, svc *WorkService, q WorkQuery) (keys []string, first WorkPage) {
	t.Helper()
	if q.Sort == "" {
		q.Sort = sortAddedAt
	}
	for q.Page = 1; ; q.Page++ {
		p, err := svc.ListWorks(context.Background(), q)
		if err != nil {
			t.Fatalf("%+v: %v", q, err)
		}
		if q.Page == 1 {
			first = p
		}
		if q.Page > p.PageCount {
			if len(p.Works) != 0 {
				t.Errorf("超过最后一页应为空, 实际 %d 部", len(p.Works))
			}
			return keys, first
		}
		if want := min(workPageSize, int(p.Total)-(int(q.Page)-1)*workPageSize); len(p.Works) != want {
			t.Errorf("第 %d 页应有 %d 部, 实际 %d", q.Page, want, len(p.Works))
		}
		for _, w := range p.Works {
			keys = append(keys, fmt.Sprintf("%s:%d", w.MediaType, w.ID))
		}
	}
}

// 每种筛选单独、两两组合都与造数时的属性对一遍: 列出的作品、总数、每类的数。
func TestDB_作品_筛选单独与两两组合(t *testing.T) {
	db, svc := openWorkDB(t)
	library := sampleLibrary()
	for _, w := range library {
		insertSample(t, db, w)
	}
	for ti, mediaType := range allTypes {
		if table, _ := lookupMediaTable(mediaType); table.TagType != "" {
			mustExec(t, db, fmt.Sprintf("INSERT INTO tags (id, name, tag_type) VALUES (%d, '甲', '%s'), (%d, '乙', '%s')", ti*10+1, table.TagType, ti*10+2, table.TagType))
		}
	}
	yes, no := true, false
	type clause struct {
		name  string
		apply func(*WorkQuery)
		match func(sampleWork) bool
	}
	anyGap := func(w sampleWork) bool {
		return w.lacks(fieldTags) || w.lacks(fieldDescription) || w.lacks(fieldReleaseDate) || w.lacks(fieldCover)
	}
	groups := [][]clause{
		{
			{"公开", func(q *WorkQuery) { q.ScopeTypes = []string{"anime", "movie", "drama", "album"} }, func(w sampleWork) bool {
				return slices.Contains([]string{"anime", "movie", "drama", "album"}, w.mediaType)
			}},
			{"只看里番", func(q *WorkQuery) { q.MediaType = "ura_anime" }, func(w sampleWork) bool { return w.mediaType == "ura_anime" }},
			{"只看音声", func(q *WorkQuery) { q.MediaType = "voice" }, func(w sampleWork) bool { return w.mediaType == "voice" }},
			{"里番的标签乙", func(q *WorkQuery) { q.MediaType, q.Filter.TagID = "ura_anime", 32 }, func(w sampleWork) bool { return w.mediaType == "ura_anime" && slices.Contains(w.tags, 32) }},
		},
		{
			{"资料不全", func(q *WorkQuery) { q.Filter.MissingAny = true }, anyGap},
			{"没有标签", func(q *WorkQuery) { q.Filter.Missing = fieldTags }, func(w sampleWork) bool { return w.lacks(fieldTags) }},
			{"没有简介", func(q *WorkQuery) { q.Filter.Missing = fieldDescription }, func(w sampleWork) bool { return w.lacks(fieldDescription) }},
			{"没有日期", func(q *WorkQuery) { q.Filter.Missing = fieldReleaseDate }, func(w sampleWork) bool { return w.lacks(fieldReleaseDate) }},
			{"没有封面", func(q *WorkQuery) { q.Filter.Missing = fieldCover }, func(w sampleWork) bool { return w.lacks(fieldCover) }},
		},
		{ // 音乐不记播放历史: 说不出有没有人看过, 两边都不列
			{"有人看过", func(q *WorkQuery) { q.Filter.Watched = &yes }, func(w sampleWork) bool { return w.viewers > 0 }},
			{"没人看过", func(q *WorkQuery) { q.Filter.Watched = &no }, func(w sampleWork) bool { return w.mediaType != "album" && w.viewers == 0 }},
		},
		{
			{"搜标题", func(q *WorkQuery) { q.Filter.Keyword = "标题 A" }, func(w sampleWork) bool { return strings.HasPrefix(w.mediaType, "a") }},
			{"搜编号", func(q *WorkQuery) { q.Filter.Keyword = "#4" }, func(w sampleWork) bool { return w.id == 4 }},
		},
	}
	check := func(clauses ...clause) {
		q := WorkQuery{ScopeTypes: allTypes}
		var names, want []string
		for _, c := range clauses {
			c.apply(&q)
			names = append(names, c.name)
		}
		for _, w := range library {
			if !slices.ContainsFunc(clauses, func(c clause) bool { return !c.match(w) }) {
				want = append(want, w.key())
			}
		}
		got, page := listAll(t, svc, q)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) || page.Total != int64(len(want)) {
			t.Errorf("%v: 总数 %d, 列出 %v\n期望 %d 部 %v", names, page.Total, got, len(want), want)
		}
		for _, c := range page.TypeCounts {
			if c.Count != 9 {
				t.Errorf("%v: 每类的数不受其他条件影响, 应为 9, 实际 %+v", names, c)
			}
		}
		if len(page.TypeCounts) != len(q.ScopeTypes) {
			t.Errorf("%v: 范围里 %d 类都要有数, 实际 %+v", names, len(q.ScopeTypes), page.TypeCounts)
		}
	}
	check()
	for i, g := range groups {
		for _, a := range g {
			check(a)
			for _, other := range groups[i+1:] {
				for _, b := range other {
					check(a, b)
				}
			}
		}
	}
}

// 「缺某一项」列出的总数与总览「需要处理」的数是同一个。
func TestDB_作品_缺资料的总数与总览一致(t *testing.T) {
	db, svc := openWorkDB(t)
	for _, w := range sampleLibrary() {
		insertSample(t, db, w)
	}
	reports := NewReportService(svc.repo, NewQualityService(svc.repo, svc), testCDN)
	reports.now = svc.now
	for _, gap := range overview(t, reports).Gaps {
		_, page := listAll(t, svc, WorkQuery{ScopeTypes: allTypes, Filter: WorkFilter{Missing: gap.Field}})
		if page.Total != gap.Total || gap.Total == 0 {
			t.Errorf("缺 %s: 作品页 %d, 总览 %d (不应为 0)", gap.Field, page.Total, gap.Total)
		}
	}
}

// 每种排序翻完所有页: 不重不漏, 次序与按「值 → 入库新旧 → 类型 → 编号」独立排出来的完全一致。
// 入库时刻两种存法 (drama 是时刻本身, 其余是 UTC 墙上时间) 混在一起也要排对。
func TestDB_作品_每种排序翻完不重不漏(t *testing.T) {
	db, svc := openWorkDB(t)
	library := sampleLibrary()
	for _, w := range library {
		insertSample(t, db, w)
	}
	last := func(w sampleWork) int64 {
		if w.viewers == 0 {
			return -1
		}
		return w.playedAt.Unix()
	}
	for sort, value := range map[WorkSort]func(sampleWork) int64{
		sortAddedAt:        func(sampleWork) int64 { return 0 },
		sortViewers:        func(w sampleWork) int64 { return int64(w.viewers) },
		sortFavorites:      func(w sampleWork) int64 { return int64(w.favorites) },
		sortWatchedSeconds: func(w sampleWork) int64 { return w.seconds },
		sortLastWatchedAt:  last,
	} {
		want := slices.Clone(library)
		slices.SortFunc(want, func(a, b sampleWork) int {
			return cmp.Or(cmp.Compare(value(b), value(a)), b.addedAt.Compare(a.addedAt),
				cmp.Compare(slices.Index(allTypes, a.mediaType), slices.Index(allTypes, b.mediaType)), cmp.Compare(b.id, a.id))
		})
		var wantKeys []string
		for _, w := range want {
			wantKeys = append(wantKeys, w.key())
		}
		if got, _ := listAll(t, svc, WorkQuery{ScopeTypes: allTypes, Sort: sort}); !slices.Equal(got, wantKeys) {
			t.Errorf("按 %s 排:\n得到 %v\n期望 %v", sort, got, wantKeys)
		}
	}
	page, err := svc.ListWorks(context.Background(), WorkQuery{ScopeTypes: allTypes, Sort: sortAddedAt, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range page.Works {
		i := slices.IndexFunc(library, func(s sampleWork) bool { return s.mediaType == w.MediaType && s.id == w.ID })
		if w.AddedAt == nil || !w.AddedAt.Equal(library[i].addedAt) {
			t.Errorf("%s 入库时刻应为 %v, 实际 %v", library[i].key(), library[i].addedAt, w.AddedAt)
		}
	}
}

// 搜索: 每一类说好要搜的列都搜得到, 不分大小写 (movie 表的列本身区分大小写), 通配符与引号按字面。
func TestDB_作品_搜索(t *testing.T) {
	db, svc := openWorkDB(t)
	mustExec(t, db,
		"INSERT INTO music_artist (id, name, aliases) VALUES (7, '本名', '[\"Betsumei\", \"別名\"]')",
		"INSERT INTO music_album (id, title, primary_artist_id, artist_credit, artist_display, album_type) VALUES (1, 'AlbumTitle', 7, '[]', 'ArtistShown', 'album')",
	)
	columns := map[string][]string{
		"anime":     {"title_cn", "title_jp", "title_en", "studio", "director"},
		"movie":     {"title_cn", "title_original", "director", "writers", "actors"},
		"drama":     {"title_cn", "title_original", "director", "actors"},
		"av":        {"code", "dmm_cid", "title", "title_en", "actress", "maker", "label", "series", "director"},
		"ura_anime": {"title_jp", "dmm_cid", "maker", "label", "series"},
		"threed":    {"title", "dmm_cid", "studio", "series"},
		"clip":      {"title", "maker", "actors"},
		"voice":     {"title", "studio", "series", "author", "source_code"},
	}
	for mediaType, cols := range columns {
		table, _ := lookupMediaTable(mediaType)
		row := map[string]any{"id": 5, "media_folder": "/x/"}
		if mediaType == "voice" {
			row["voice_type"], row["source_md5"], row["audio_fingerprint"] = "audio_drama", "0", ""
		} else {
			row["cover_url"] = ""
		}
		for i, col := range cols {
			row[col] = fmt.Sprintf("Col%dIn%s", i, strings.ReplaceAll(mediaType, "_", ""))
		}
		if err := db.Table(table.Table).Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, db, "INSERT INTO clip (id, title, media_folder) VALUES (61, '100%真的', '/a/'), (62, 'a_b', '/b/'), (63, 'it''s \\\\ ok', '/c/'), (64, 'axb 100', '/d/')")
	find := func(keyword string) string {
		keys, _ := listAll(t, svc, WorkQuery{ScopeTypes: allTypes, Filter: WorkFilter{Keyword: keyword}})
		return strings.Join(keys, " ")
	}
	for mediaType, cols := range columns {
		for i, col := range cols {
			keyword := fmt.Sprintf("cOL%din%s", i, strings.ReplaceAll(mediaType, "_", ""))
			if got := find(keyword); got != mediaType+":5" {
				t.Errorf("搜 %s.%s: 得到 %q", mediaType, col, got)
			}
		}
	}
	for keyword, want := range map[string]string{
		"albumtitle": "album:1", "artistshown": "album:1", "betsumei": "album:1", "別名": "album:1",
		"%": "clip:61", "_": "clip:62", "a_b": "clip:62", "'": "clip:63", `\`: "clip:63", "' OR 1=1 -- ": "",
		"0%真": "clip:61", "  100%真的 ": "clip:61",
		"63": "clip:63", "#63": "clip:63", "6": "av:5" /* 列名里带 6 的那一部; 编号要整个相等, 61–64 不算 */, "没有这样的作品": "",
	} {
		if got := find(keyword); got != want {
			t.Errorf("搜 %q: 得到 %q, 期望 %q", keyword, got, want)
		}
	}
	long := strings.Repeat("长", keywordMaxLength)
	if got := find(long); got != "" {
		t.Errorf("刚好 %d 个字应能搜 (没有结果), 得到 %q", keywordMaxLength, got)
	}
	var invalid invalidQueryError
	if _, err := svc.ListWorks(context.Background(), WorkQuery{ScopeTypes: allTypes, Sort: sortAddedAt, Page: 1, Filter: WorkFilter{Keyword: long + "长"}}); !errors.As(err, &invalid) {
		t.Errorf("超长的搜索词应报条件不成立, 实际 %v", err)
	}
}
