package admin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"
)

func openQualityDB(t *testing.T) (*gorm.DB, *QualityService) {
	t.Helper()
	db, works := openWorkDB(t)
	svc := NewQualityService(works.repo, works)
	svc.now = works.now
	return db, svc
}

// measuredAt 造数里量的时间: 站点时区 2031-03-01 12:00, 写成 UTC 墙上时间。
const measuredAt = "2031-03-01 03:00:00"

func measureRow(mediaType string, id, episode, width, height, k, seconds int) string {
	picture := "NULL,NULL,NULL"
	if width > 0 {
		picture = fmt.Sprintf("%d,%d,%d", width, height, k)
	}
	return fmt.Sprintf("REPLACE INTO media_quality (media_type, media_id, episode, width, height, bitrate_k, duration_s, measured_at) VALUES ('%s',%d,%d,%s,%d,'%s')",
		mediaType, id, episode, picture, seconds, measuredAt)
}

func insertWorks(t *testing.T, db *gorm.DB, mediaType string, ids ...int64) {
	t.Helper()
	for _, id := range ids {
		insertSample(t, db, sampleWork{mediaType: mediaType, id: id, addedAt: reportNow.Add(-time.Duration(id) * time.Hour)})
	}
}

func quality(t *testing.T, svc *QualityService, ref workRef) workQuality {
	t.Helper()
	w, err := svc.WorkQuality(context.Background(), ref)
	if err != nil || w == nil {
		t.Fatalf("%s 的画质取不到: %v %v", ref, w, err)
	}
	return *w
}

// 一个事实只放一处: 每类的数字从各自的地方取。
func TestDB_画质_数字从各自的地方取(t *testing.T) {
	db, svc := openQualityDB(t)
	insertWorks(t, db, "anime", 1)
	insertWorks(t, db, "ura_anime", 1)
	insertWorks(t, db, "movie", 1)
	insertWorks(t, db, "voice", 1, 2)
	insertWorks(t, db, "album", 1)
	mustExec(t, db,
		"UPDATE anime SET total_episodes = 5 WHERE id = 1",
		measureRow("anime", 1, 1, 1920, 1080, 3000, 1400), measureRow("anime", 1, 2, 0, 0, 0, 1402), measureRow("anime", 1, 3, 0, 0, 0, 1404), measureRow("anime", 1, 4, 0, 0, 0, 900),
		"UPDATE media_quality SET source_bitrate_k = 1200 WHERE media_type = 'anime' AND episode = 1",
		measureRow("ura_anime", 1, 1, 1280, 720, 4000, 1000), "UPDATE ura_anime SET source_bitrate_k = 1655 WHERE id = 1",
		"UPDATE media_quality SET source_bitrate_k = 9 WHERE media_type = 'ura_anime'", // 不该写在这里的, 写了也不能盖掉媒体表里的
		measureRow("movie", 1, 1, 1920, 816, 5000, 5000), "UPDATE movie SET runtime = 100, resolution = '2160p' WHERE id = 1",
		"UPDATE voice SET source_bitrate_k = 96, duration_sec = 620 WHERE id = 1",
	)
	if w := quality(t, svc, workRef{"anime", 1}); w.SourceBitrateK != 1200 || w.Seconds != 1401 || w.RegisteredEpisodes != 5 || !reflect.DeepEqual(w.Short, []shortEpisode{{4, 501}}) ||
		!w.Episodes[0].MeasuredAt.Equal(time.Date(2031, 3, 1, 3, 0, 0, 0, time.UTC)) {
		t.Errorf("动画: %+v", w)
	}
	if w := quality(t, svc, workRef{"ura_anime", 1}); w.SourceBitrateK != 1655 || w.paddedSource() != 1655 {
		t.Errorf("里番的片源码率应来自 ura_anime 表, 实际 %d", w.SourceBitrateK)
	}
	if w := quality(t, svc, workRef{"movie", 1}); w.RegisteredSeconds != 6000 || !w.ShortOfRuntime || !slices.Contains(w.notes(), "资料里写的是 2160p，实际播放的是 1080p。") {
		t.Errorf("电影: %+v %q", w, w.notes())
	}
	if w := quality(t, svc, workRef{"voice", 1}); !w.Audio || w.BitrateK != 96 || w.Seconds != 620 || w.low(defaultBitrateLineK) != lowAudio || w.clarityName() != "音频" {
		t.Errorf("音声: %+v", w)
	}
	if w := quality(t, svc, workRef{"voice", 2}); w.Measured {
		t.Errorf("没有码率的音声应是还没量: %+v", w)
	}
	for _, ref := range []workRef{{"album", 1}, {"anime", 99}, {"song", 1}} {
		if w, err := svc.WorkQuality(context.Background(), ref); w != nil || err != nil {
			t.Errorf("%s 没有画质可说, 实际 %+v %v", ref, w, err)
		}
	}
}

// qualitySample 造数用的一部作品, 与它该落在哪里 (手写, 不经过被测的规则)。
type qualitySample struct {
	ref    workRef
	rows   []string
	low    string // "" / sd / hd / bitrate / audio; 码率线 2000
	low3   string // 码率线 3000
	short  int    // 短得最多的一集少了多少秒
	mark   qualityMark
	rank   int // 最差在前的名次, 小的在前; 没量的不写
	noData bool
}

func qualityLibrary() []qualitySample {
	one := func(mediaType string, id int64, width, height, k int) (workRef, []string) {
		return workRef{mediaType, id}, []string{measureRow(mediaType, int(id), 1, width, height, k, 1400)}
	}
	var out []qualitySample
	put := func(ref workRef, rows []string, s qualitySample) {
		s.ref, s.rows = ref, rows
		out = append(out, s)
	}
	mk := func(mediaType string, id int64, width, height, k int, s qualitySample) {
		ref, rows := one(mediaType, id, width, height, k)
		put(ref, rows, s)
	}
	mk("ura_anime", 1, 640, 480, 700, qualitySample{low: "sd", low3: "sd", rank: 1})
	mk("ura_anime", 2, 854, 480, 5000, qualitySample{low: "sd", low3: "sd", rank: 2, mark: markReplace})
	mk("av", 1, 1280, 720, 1000, qualitySample{low: "hd", low3: "hd", rank: 3})
	mk("ura_anime", 3, 1280, 720, 6000, qualitySample{low: "hd", low3: "hd", rank: 4, mark: markAccepted})
	mk("movie", 1, 1920, 800, 1500, qualitySample{low: "bitrate", low3: "bitrate", rank: 6})
	mk("movie", 2, 1920, 1080, 2500, qualitySample{low3: "bitrate", rank: 7})
	mk("av", 2, 1920, 1080, 9000, qualitySample{rank: 9, mark: markReplace})
	mk("clip", 1, 3840, 2160, 800, qualitySample{rank: 11})
	// 五集的动画, 有短的
	episodes := func(id int, k int, seconds ...int) []string {
		rows := []string{measureRow("anime", id, 1, 1920, 1080, k, seconds[0])}
		for i, s := range seconds[1:] {
			rows = append(rows, measureRow("anime", id, i+2, 0, 0, 0, s))
		}
		return rows
	}
	put(workRef{"anime", 1}, episodes(1, 7000, 1400, 1300, 1400, 1400, 1400), qualitySample{short: 100, rank: 8})
	put(workRef{"anime", 2}, episodes(2, 1100, 1400, 1400, 1000, 1400, 1370), qualitySample{low: "bitrate", low3: "bitrate", short: 400, rank: 5})
	put(workRef{"anime", 3}, episodes(3, 10000, 1400, 1400, 700, 1400, 1400), qualitySample{short: 700, rank: 10, mark: markAccepted})
	put(workRef{"voice", 1}, []string{"UPDATE voice SET source_bitrate_k = 64, duration_sec = 60 WHERE id = 1"}, qualitySample{low: "audio", low3: "audio", rank: 12})
	put(workRef{"voice", 2}, []string{"UPDATE voice SET source_bitrate_k = 320, duration_sec = 60 WHERE id = 2"}, qualitySample{rank: 13})
	put(workRef{"anime", 4}, nil, qualitySample{noData: true})
	put(workRef{"drama", 1}, []string{measureRow("drama", 1, 1, 0, 0, 0, 1400)}, qualitySample{noData: true}) // 只量了时长
	return out
}

func insertQualityLibrary(t *testing.T, db *gorm.DB) []qualitySample {
	t.Helper()
	library := qualityLibrary()
	for _, s := range library {
		insertWorks(t, db, s.ref.MediaType, s.ref.ID)
		mustExec(t, db, s.rows...)
		switch s.mark {
		case markReplace:
			mustExec(t, db, fmt.Sprintf("INSERT INTO media_issues (media_type, media_id, issue_type, blocking, detected_by, detected_at) VALUES ('%s',%d,'low_quality',0,'admin_console','2031-03-05 00:00:00')", s.ref.MediaType, s.ref.ID))
		case markAccepted:
			mustExec(t, db, fmt.Sprintf("INSERT INTO media_issues (media_type, media_id, issue_type, blocking, detected_by, detected_at, resolved_at, resolution) VALUES ('%s',%d,'low_quality',0,'admin_console','2031-03-05 00:00:00','2031-03-05 00:00:00','accepted')", s.ref.MediaType, s.ref.ID))
		}
	}
	insertWorks(t, db, "album", 1) // 不看画质, 哪里都不该出现
	// 别的种类的问题不是画质标记
	mustExec(t, db, "INSERT INTO media_issues (media_type, media_id, issue_type, detected_by, detected_at) VALUES ('ura_anime',1,'hls_missing','manual','2031-03-05 00:00:00')")
	return library
}

func listQuality(t *testing.T, svc *QualityService, q QualityQuery) (refs []string, page QualityPage) {
	t.Helper()
	if q.BitrateLineK == 0 {
		q.BitrateLineK = defaultBitrateLineK
	}
	if q.State == "" {
		q.State = qualityPending
	}
	for n := int32(1); ; n++ {
		p, err := svc.ListQuality(context.Background(), q, n)
		if err != nil {
			t.Fatalf("%+v 第 %d 页: %v", q, n, err)
		}
		if n == 1 {
			page = p
		}
		for _, item := range p.Items {
			refs = append(refs, item.Quality.String())
			if item.Work.ID != item.Quality.ID || item.Work.MediaType != item.Quality.MediaType || item.Work.Title == "" {
				t.Errorf("作品与画质对不上: %+v", item)
			}
		}
		if n >= p.PageCount {
			return refs, page
		}
	}
}

// 每一栏、每种偏低、每条线、每类, 单独与两两组合, 都与手写的期望一致。
func TestDB_画质_筛选(t *testing.T) {
	db, svc := openQualityDB(t)
	library := insertQualityLibrary(t, db)
	inState := map[QualityState]func(qualitySample, string) bool{
		qualityPending:    func(s qualitySample, low string) bool { return s.mark == "" && low != "" },
		qualityReplace:    func(s qualitySample, _ string) bool { return s.mark == markReplace },
		qualityAccepted:   func(s qualitySample, _ string) bool { return s.mark == markAccepted },
		qualityShort:      func(s qualitySample, _ string) bool { return s.mark == "" && s.short > 0 },
		qualityUnmeasured: func(s qualitySample, _ string) bool { return s.noData },
		qualityAll:        func(qualitySample, string) bool { return true },
	}
	for _, mediaType := range []string{"", "anime", "ura_anime", "av", "movie", "voice", "threed"} {
		for state, in := range inState {
			for _, reason := range []lowReason{lowNone, lowSD, lowHD, lowBitrate, lowAudio} {
				for _, line := range []int32{2000, 3000} {
					want, counted := []string{}, int64(0)
					for _, s := range library {
						low := s.low
						if line == 3000 {
							low = s.low3
						}
						if mediaType != "" && s.ref.MediaType != mediaType || !in(s, low) {
							continue
						}
						counted++
						if reason == lowNone || low == string(reason) {
							want = append(want, s.ref.String())
						}
					}
					got, page := listQuality(t, svc, QualityQuery{MediaType: mediaType, State: state, Low: reason, BitrateLineK: line})
					sorted := slices.Sorted(slices.Values(got))
					slices.Sort(want)
					name := fmt.Sprintf("类型 %q 栏 %s 偏低 %q 线 %d", mediaType, state, reason, line)
					if !slices.Equal(sorted, want) || page.Total != int64(len(want)) {
						t.Errorf("%s: 应为 %v\n实际 %v (总数 %d)", name, want, sorted, page.Total)
					}
					if page.Counts[state] != counted {
						t.Errorf("%s: 这一栏的数应为 %d, 实际 %d", name, counted, page.Counts[state])
					}
					if page.ReplaceTotal != 2 {
						t.Errorf("%s: 要换源的合计不随条件变, 应为 2, 实际 %d", name, page.ReplaceTotal)
					}
				}
			}
		}
	}
}

func TestDB_画质_次序(t *testing.T) {
	db, svc := openQualityDB(t)
	library := insertQualityLibrary(t, db)
	mustExec(t, db,
		watchRow(userOne, "movie", 2, 1, "2030-01-01 00:00:00", 50), watchRow(userOne, "av", 2, 1, "2031-03-01 00:00:00", 90),
		"INSERT INTO history (user_id, media_type, media_id, episode, played_at) VALUES ("+userOne+", 'clip', 1, 1, NOW())") // 看过, 但没有时长
	expect := func(name string, got []string, less func(a, b qualitySample) int) {
		t.Helper()
		sorted := slices.Clone(library)
		slices.SortStableFunc(sorted, func(a, b qualitySample) int {
			if a.noData != b.noData { // 还没量的总在最后
				if a.noData {
					return 1
				}
				return -1
			}
			if n := less(a, b); n != 0 {
				return n
			}
			return a.rank - b.rank
		})
		var want []string
		for _, s := range sorted {
			want = append(want, s.ref.String())
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n应为 %v\n实际 %v", name, want, got)
		}
	}
	got, _ := listQuality(t, svc, QualityQuery{State: qualityAll, Sort: sortWorstQuality})
	expect("最差的在前", got, func(a, b qualitySample) int { return 0 })
	got, _ = listQuality(t, svc, QualityQuery{State: qualityAll, Sort: sortQualityAdded})
	expect("最近入库的在前 (编号小的入库晚)", got, func(a, b qualitySample) int { return int(a.ref.ID - b.ref.ID) })
	watched := map[string]int{"av:2": 90, "movie:2": 50, "clip:1": 1}
	got, _ = listQuality(t, svc, QualityQuery{State: qualityAll, Sort: sortQualityWatched})
	expect("看得最多的在前", got, func(a, b qualitySample) int { return watched[b.ref.String()] - watched[a.ref.String()] })
	got, _ = listQuality(t, svc, QualityQuery{State: qualityShort, Sort: sortWorstQuality})
	if want := []string{"anime:2", "anime:1"}; !slices.Equal(got, want) {
		t.Errorf("少了一截: 短得多的在前, 应为 %v, 实际 %v", want, got)
	}
}

// 同值很多时翻完所有页不重不漏; 超过最后一页是空的, 不报错。
func TestDB_画质_翻页(t *testing.T) {
	db, svc := openQualityDB(t)
	for id := range int64(45) {
		insertSample(t, db, sampleWork{mediaType: "av", id: id + 1, addedAt: reportNow.Add(-time.Hour)})
		mustExec(t, db, measureRow("av", int(id+1), 1, 1280, 720, 1000, 1400))
	}
	for _, sort := range []QualitySort{sortWorstQuality, sortQualityWatched, sortQualityAdded} {
		got, page := listQuality(t, svc, QualityQuery{Sort: sort})
		seen := map[string]bool{}
		for _, ref := range got {
			seen[ref] = true
		}
		if len(got) != 45 || len(seen) != 45 || page.PageCount != 3 || page.Total != 45 || len(page.Items) != qualityPageSize {
			t.Errorf("%s: 应翻出 45 部不重复, 实际 %d 部 (去重 %d), %d 页", sort, len(got), len(seen), page.PageCount)
		}
	}
	p, err := svc.ListQuality(context.Background(), QualityQuery{State: qualityPending, BitrateLineK: 2000, Sort: sortWorstQuality}, 4)
	if err != nil || len(p.Items) != 0 || p.Total != 45 {
		t.Errorf("超过最后一页应为空, 实际 %d 部 %v", len(p.Items), err)
	}
}

// 各类的数: 标没标都算, 加起来等于合计; 不看画质的类型不在里面, 一部都没有的类型也列出来。
func TestDB_画质_各类的数(t *testing.T) {
	db, svc := openQualityDB(t)
	insertQualityLibrary(t, db)
	_, page := listQuality(t, svc, QualityQuery{MediaType: "av"})
	stat := func(total, unmeasured int64, low map[lowReason]int64) QualityStat {
		return QualityStat{Total: total, Unmeasured: unmeasured, Low: low}
	}
	want := map[string]QualityStat{
		"":          stat(15, 2, map[lowReason]int64{lowSD: 2, lowHD: 2, lowBitrate: 2, lowAudio: 1}),
		"anime":     stat(4, 1, map[lowReason]int64{lowBitrate: 1}),
		"drama":     stat(1, 1, map[lowReason]int64{}),
		"av":        stat(2, 0, map[lowReason]int64{lowHD: 1}),
		"ura_anime": stat(3, 0, map[lowReason]int64{lowSD: 2, lowHD: 1}),
		"movie":     stat(2, 0, map[lowReason]int64{lowBitrate: 1}),
		"threed":    stat(0, 0, map[lowReason]int64{}),
		"clip":      stat(1, 0, map[lowReason]int64{}),
		"voice":     stat(2, 0, map[lowReason]int64{lowAudio: 1}),
	}
	got := map[string]QualityStat{}
	for _, s := range append([]QualityStat{page.Overall}, page.Types...) {
		name := s.MediaType
		s.MediaType = ""
		got[name] = s
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("应为 %v\n实际 %v", want, got)
	}
	if page.MeasuredAt == nil || !page.MeasuredAt.Equal(time.Date(2031, 3, 1, 3, 0, 0, 0, time.UTC)) {
		t.Errorf("最近一次量的时间不对: %v", page.MeasuredAt)
	}
	_, page = listQuality(t, svc, QualityQuery{State: qualityAll})
	if page.Total != 15 || page.Selectable != 13 {
		t.Errorf("全部 15 部、能标的 13 部, 实际 %d / %d", page.Total, page.Selectable)
	}
}

// 总览与左边栏的数 = 画质页两栏的数。
func TestDB_画质_总览与画质页一致(t *testing.T) {
	db, svc := openQualityDB(t)
	insertQualityLibrary(t, db)
	todo, err := svc.Todo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byType := func(tally WorkTally) map[string]int64 {
		out := map[string]int64{}
		for _, c := range tally.ByType {
			out[c.MediaType] = c.Count
		}
		return out
	}
	if todo.Low.Total != 5 || !maps.Equal(byType(todo.Low), map[string]int64{"anime": 1, "av": 1, "ura_anime": 1, "movie": 1, "voice": 1}) {
		t.Errorf("偏低: %+v", todo.Low)
	}
	if todo.Short.Total != 2 || !maps.Equal(byType(todo.Short), map[string]int64{"anime": 2}) {
		t.Errorf("少了一截: %+v", todo.Short)
	}
	reports := NewReportService(svc.repo, svc, testCDN)
	reports.now = svc.now
	if o := overview(t, reports); !reflect.DeepEqual(o.Quality, todo) {
		t.Errorf("总览应给同一份数: %+v", o.Quality)
	}
}

// 选中全部 / 换源清单: 与列表同样的条件与次序, 不分页, 去掉还没量的。
func TestDB_画质_选中全部(t *testing.T) {
	db, svc := openQualityDB(t)
	insertQualityLibrary(t, db)
	for _, state := range qualityStates {
		q := QualityQuery{State: state, BitrateLineK: 3000, Sort: sortWorstQuality}
		listed, page := listQuality(t, svc, q)
		items, err := svc.ListQualitySelection(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, item := range items {
			got = append(got, item.Quality.String())
			if item.Title != "标题 "+item.Quality.String() {
				t.Errorf("标题不对: %+v", item)
			}
		}
		listed = slices.DeleteFunc(listed, func(ref string) bool { return ref == "anime:4" || ref == "drama:1" })
		if !slices.Equal(got, listed) || page.Selectable != int64(len(got)) {
			t.Errorf("%s: 应为 %v (能标 %d)\n实际 %v", state, listed, page.Selectable, got)
		}
	}
}

func TestDB_空库_画质(t *testing.T) {
	_, svc := openQualityDB(t)
	refs, page := listQuality(t, svc, QualityQuery{State: qualityAll})
	if len(refs) != 0 || page.PageCount != 1 || page.MeasuredAt != nil || len(page.Types) != 8 {
		t.Errorf("空库应有 8 类、1 页、没有量的时间: %+v", page)
	}
	if todo, err := svc.Todo(context.Background()); err != nil || todo.Low.Total != 0 || todo.Short.Total != 0 {
		t.Errorf("空库没有要处理的: %+v %v", todo, err)
	}
	if items, err := svc.ListQualitySelection(context.Background(), QualityQuery{State: qualityAll, BitrateLineK: 2000}); err != nil || len(items) != 0 {
		t.Errorf("空库选中全部: %v %v", items, err)
	}
}

func Test画质_条件写错(t *testing.T) {
	svc := NewQualityService(nil, nil) // 不碰数据库就拒绝
	good := QualityQuery{State: qualityPending, BitrateLineK: 2000}
	for name, change := range map[string]func(*QualityQuery){
		"不认识的类型": func(q *QualityQuery) { q.MediaType = "song" },
		"音乐不看画质": func(q *QualityQuery) { q.MediaType = "album" },
		"线低于下限":  func(q *QualityQuery) { q.BitrateLineK = minBitrateLineK - 1 },
		"线高于上限":  func(q *QualityQuery) { q.BitrateLineK = maxBitrateLineK + 1 },
	} {
		q := good
		change(&q)
		var invalid invalidQueryError
		if _, err := svc.ListQuality(context.Background(), q, 1); !errors.As(err, &invalid) {
			t.Errorf("%s: 列表应拒绝, 实际 %v", name, err)
		}
		if _, err := svc.ListQualitySelection(context.Background(), q); !errors.As(err, &invalid) {
			t.Errorf("%s: 选中全部应拒绝, 实际 %v", name, err)
		}
	}
	var invalid invalidQueryError
	if _, err := svc.ListQuality(context.Background(), good, 0); !errors.As(err, &invalid) {
		t.Errorf("第 0 页应拒绝, 实际 %v", err)
	}
}
