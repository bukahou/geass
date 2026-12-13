package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// ---- 多选时长档 (给批 9 的栏目「30 分钟以内」加的 QueryVoices 条件) ----

func TestQueryVoices_多选时长档_任一档_与单选互斥(t *testing.T) {
	svc := NewVoiceQueryService(voiceFixture().sources())
	ad := libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC
	short, medium := libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT, libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_MEDIUM
	f := &libraryv1.VoiceFilter{VoiceType: "audio_drama", Durations: []libraryv1.VoiceDurationRange{medium, short, medium}}
	ids, total, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: f, Order: ad})
	// 15 分钟以内 {1, 10} ∪ 15–30 {2, 3, 9}; 时长未知的 7 不算
	if want := []int64{1, 2, 3, 9, 10}; !slices.Equal(sorted(ids), want) || total != 5 {
		t.Fatalf("应 %v (total 5), 实际 %v (total %d)", want, ids, total)
	}
	// 只给一档与单选那一档相同 (阳性对照)
	one, _, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", Durations: []libraryv1.VoiceDurationRange{short}}, Order: ad})
	single, _, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", Duration: short}, Order: ad})
	if !slices.Equal(one, single) {
		t.Fatalf("durations=[short] 应与 duration=short 相同: %v vs %v", one, single)
	}
	for name, bad := range map[string]*libraryv1.VoiceFilter{
		"与单选同时给": {VoiceType: "audio_drama", Duration: short, Durations: []libraryv1.VoiceDurationRange{medium}},
		"不认识的档":  {VoiceType: "audio_drama", Durations: []libraryv1.VoiceDurationRange{99}},
		"零值":     {VoiceType: "audio_drama", Durations: []libraryv1.VoiceDurationRange{0}},
		"超过档数":   {VoiceType: "audio_drama", Durations: []libraryv1.VoiceDurationRange{1, 2, 3, 4, 1}},
	} {
		if _, err := svc.QueryVoices(context.Background(), &libraryv1.QueryVoicesRequest{Filter: bad}); !errors.Is(err, ErrBadVoiceQuery) {
			t.Errorf("%s: 应报参数错误, 实际 %v", name, err)
		}
	}
}

func TestVoiceCriteria_摘要_不带多选时长档时与加条件之前相同_带了就不同(t *testing.T) {
	c := VoiceCriteria{VoiceType: "audio_drama", TagIDs: []int64{3, 7}, Author: "A", Duration: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT}
	order := libraryv1.VoiceOrder_VOICE_ORDER_RANDOM
	// 加多选时长档之前的写法 (照抄): 不带它的查询摘要不变, 部署那一刻翻到一半的游标仍可用
	canon := strings.Join([]string{"v1", c.VoiceType, "3,7", "false", strconv.Quote(c.Author),
		c.SeriesKind.String(), c.ListenStatus.String(), c.Rating.String(), c.Duration.String(), "false", order.String()}, "|")
	sum := sha256.Sum256([]byte(canon))
	if got, want := c.digest(order), hex.EncodeToString(sum[:8]); got != want {
		t.Fatalf("不带多选时长档的摘要变了: %s, 应 %s", got, want)
	}
	c2 := c
	c2.Duration = 0
	c2.Durations = []libraryv1.VoiceDurationRange{libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT}
	if c2.digest(order) == c.digest(order) {
		t.Fatal("单选与多选是两个查询, 摘要不该相同")
	}
}

// ---- 「今天」 ----

func TestLocalDay_按时区取日期_缺省东京_认不出的报错(t *testing.T) {
	now := time.Date(2026, 12, 13, 16, 30, 0, 0, time.UTC) // 东京已是 12-14 01:30
	cases := []struct{ zone, wantZone, wantDate string }{
		{"", "Asia/Tokyo", "2026-12-14"},
		{"Asia/Tokyo", "Asia/Tokyo", "2026-12-14"},
		{"UTC", "UTC", "2026-12-13"},
		{"America/Los_Angeles", "America/Los_Angeles", "2026-12-13"},
	}
	for _, c := range cases {
		zone, date, start, err := localDay(c.zone, now)
		if err != nil || zone != c.wantZone || date != c.wantDate {
			t.Errorf("%q: 应 %s %s, 实际 %s %s (%v)", c.zone, c.wantZone, c.wantDate, zone, date, err)
			continue
		}
		if start.After(now) || now.Sub(start) >= 24*time.Hour || start.Format(time.DateOnly) != date {
			t.Errorf("%q: 当地零点不对: %v", c.zone, start)
		}
	}
	for _, bad := range []string{"Local", "Mars/Olympus", "../etc/passwd", "/etc/localtime", "asia/tokyo ", string(make([]byte, 65))} {
		if _, _, _, err := localDay(bad, now); !errors.Is(err, ErrBadVoiceQuery) {
			t.Errorf("%q: 应报参数错误, 实际 %v", bad, err)
		}
	}
}

// ---- 今天的一批 ----

var tokyo = func() *time.Location {
	l, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		panic(err)
	}
	return l
}()

var dayStart = time.Date(2026, 12, 13, 0, 0, 0, 0, tokyo)

func playedAt(id int64, completed bool, at time.Time) VoiceProgress {
	return VoiceProgress{MediaID: id, Progress: &historyv1.EpisodeProgress{Episode: 1, IsCompleted: completed}, PlayedAt: at}
}

// todayRows 40 集:
//
//	1–10 今天以前听过 (偶数听完); 其中 3 = 5 星、4 = 4 星 (高分池), 5 = 2 星 (不出), 6 = 3 星 (其余池)
//	11–12 今天才听 (留在没听过那一池); 13 没听过但 1 星 (不出); 14 没听过、5 星 (仍在没听过那一池); 15–40 没听过
func todayRows() []voiceRow {
	var entries []VoiceEntry
	for id := int64(1); id <= 40; id++ {
		entries = append(entries, VoiceEntry{ID: id, DurationSec: int32(100 * id), TagIDs: []int64{id % 3}})
	}
	var progress []VoiceProgress
	for id := int64(1); id <= 10; id++ {
		progress = append(progress, playedAt(id, id%2 == 0, dayStart.Add(-time.Duration(id)*time.Hour)))
	}
	progress = append(progress, playedAt(11, true, dayStart.Add(time.Hour)), playedAt(12, false, dayStart))
	marks := VoiceMarks{Stars: map[int64]int32{3: 5, 4: 4, 5: 2, 6: 3, 13: 1, 14: 5}, NotRecommendedStars: favoriteNotRecommended()}
	return joinVoiceRows(entries, progress, marks)
}

func pickIDs(ps []todayPick) []int64 {
	out := make([]int64, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.row.ID)
	}
	return out
}

func TestPickTodayBatch_同一天同一批稳定_换一批不同_各批先轮完没听过的(t *testing.T) {
	rows := todayRows()
	seed := todaySeed("u1", "2026-12-13", "audio_drama")
	b0 := pickIDs(pickTodayBatch(rows, dayStart, seed, 0, 5))
	if len(b0) != 5 || !slices.Equal(b0, pickIDs(pickTodayBatch(rows, dayStart, seed, 0, 5))) {
		t.Fatalf("同一参数两次应相同且 5 集: %v", b0)
	}
	if slices.Equal(b0, pickIDs(pickTodayBatch(rows, dayStart, seed, 1, 5))) {
		t.Fatal("换一批应不同")
	}
	if slices.Equal(b0, pickIDs(pickTodayBatch(rows, dayStart, todaySeed("u1", "2026-12-14", "audio_drama"), 0, 5))) {
		t.Fatal("换一天应不同")
	}
	if slices.Equal(b0, pickIDs(pickTodayBatch(rows, dayStart, todaySeed("u2", "2026-12-13", "audio_drama"), 0, 5))) {
		t.Fatal("换一个人应不同")
	}

	// 没听过那一池 = 11, 12, 14, 15–40 (29 集); 先把它们轮完, 中间只插高分 (3、4), 之后才轮到以前听过的其余 (1, 2, 6–10)
	fresh := map[int64]bool{11: true, 12: true, 14: true}
	for id := int64(15); id <= 40; id++ {
		fresh[id] = true
	}
	seen := map[int64]int{}
	freshLeft := len(fresh)
	for k := 0; freshLeft > 0; k++ {
		if k > 20 {
			t.Fatal("轮了 20 批还没把没听过的轮完")
		}
		for _, p := range pickTodayBatch(rows, dayStart, seed, k, 5) {
			id := p.row.ID
			switch {
			case id == 5 || id == 13:
				t.Fatalf("第 %d 批出了 1–2 星的 %d", k, id)
			case id == 3 || id == 4:
				if p.reason != libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_RATED {
					t.Fatalf("%d 应是高分, 实际 %v", id, p.reason)
				}
			case fresh[id]:
				if seen[id] > 0 {
					t.Fatalf("没听过的还没轮完, %d 就出了第二次 (第 %d 批)", id, k)
				}
				freshLeft--
			default:
				if freshLeft > 0 {
					t.Fatalf("没听过的还剩 %d 集, 第 %d 批就出了以前听过的 %d", freshLeft, k, id)
				}
			}
			seen[id]++
		}
	}
}

func TestPickTodayBatch_偶尔混一集高分_约三批一次(t *testing.T) {
	rows := todayRows()
	seed := todaySeed("u1", "2026-12-13", "audio_drama")
	withRated := 0
	for k := 0; k < 300; k++ {
		ps := pickTodayBatch(rows, dayStart, seed, k, 5)
		n := 0
		for _, p := range ps {
			if p.reason == libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_RATED {
				n++
			}
		}
		if n > 1 || len(ps) != 5 {
			t.Fatalf("第 %d 批: 高分最多一集、每批 5 集, 实际高分 %d 集、%d 集", k, n, len(ps))
		}
		withRated += n
	}
	if withRated < 70 || withRated > 130 {
		t.Fatalf("300 批里带高分的应约 100 批, 实际 %d", withRated)
	}
}

func TestPickTodayBatch_听了这一批里的一集_这一批不变_理由换成今天听过(t *testing.T) {
	rows := todayRows()
	seed := todaySeed("u1", "2026-12-13", "audio_drama")
	before := pickTodayBatch(rows, dayStart, seed, 0, 5)
	var target int64
	for _, p := range before {
		if p.reason == libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_UNPLAYED {
			target = p.row.ID
			break
		}
	}
	if target == 0 {
		t.Fatal("夹具里第 0 批应有没听过的")
	}
	for i := range rows {
		if rows[i].ID == target {
			p := playedAt(target, false, dayStart.Add(3*time.Hour))
			rows[i].progress = &p
			rows[i].stars = 5 // 听完顺手打了高分: 也不挪走
		}
	}
	after := pickTodayBatch(rows, dayStart, seed, 0, 5)
	if !slices.Equal(pickIDs(before), pickIDs(after)) {
		t.Fatalf("听了 %d 之后第 0 批变了: %v → %v", target, pickIDs(before), pickIDs(after))
	}
	for _, p := range after {
		if p.row.ID == target && p.reason != libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_PLAYED_TODAY {
			t.Fatalf("%d 的理由应是今天听过, 实际 %v", target, p.reason)
		}
	}
	// 阳性对照: 打 1 星的就从这一批里去掉 (经 voiceRowOf 重建这一行, 与线上同一个判定)
	marks := VoiceMarks{Stars: map[int64]int32{target: 1}, NotRecommendedStars: favoriteNotRecommended()}
	for i := range rows {
		if rows[i].ID == target {
			rows[i] = voiceRowOf(rows[i].VoiceEntry, rows[i].progress, marks)
		}
	}
	if slices.Contains(pickIDs(pickTodayBatch(rows, dayStart, seed, 0, 5)), target) {
		t.Fatalf("打了 1 星的 %d 不该再出现", target)
	}
}

func TestPickTodayBatch_候选不够时循环_只有高分时整批取高分_空库为空(t *testing.T) {
	rows := joinVoiceRows([]VoiceEntry{{ID: 1}, {ID: 2}, {ID: 3}}, nil, VoiceMarks{})
	seed := "s"
	for k := 0; k < 5; k++ {
		ids := pickIDs(pickTodayBatch(rows, dayStart, seed, k, 5))
		if !slices.Equal(sorted(ids), []int64{1, 2, 3}) {
			t.Fatalf("只有 3 集时每批应是这 3 集各一次, 第 %d 批 %v", k, ids)
		}
	}
	before := dayStart.Add(-time.Hour)
	onlyRated := joinVoiceRows([]VoiceEntry{{ID: 1}, {ID: 2}},
		[]VoiceProgress{playedAt(1, true, before), playedAt(2, true, before)}, VoiceMarks{Stars: map[int64]int32{1: 5, 2: 4}})
	if ids := pickIDs(pickTodayBatch(onlyRated, dayStart, seed, 0, 5)); !slices.Equal(sorted(ids), []int64{1, 2}) {
		t.Fatalf("只剩高分时整批取高分, 实际 %v", ids)
	}
	if got := pickTodayBatch(nil, dayStart, seed, 0, 5); len(got) != 0 {
		t.Fatalf("空库应为空, 实际 %v", got)
	}
}

func TestTodayBatchOf_总时长等于各集之和_每库数量(t *testing.T) {
	rows := todayRows()
	for vt, want := range map[string]int{"audio_drama": 5, "hanmai": 8, "other": 5} {
		b := todayBatchOf(rows, dayStart, "s", 2, todayBatchSize(vt))
		var sum int64
		for _, it := range b.GetItems() {
			for _, r := range rows {
				if r.ID == it.GetItem().GetMediaId() {
					sum += int64(r.DurationSec)
					if !slices.Equal(it.GetTagIds(), r.TagIDs) {
						t.Errorf("%d 的标签应原样给出", r.ID)
					}
				}
			}
		}
		if len(b.GetItems()) != want || b.GetTotalDurationSec() != sum || b.GetBatch() != 2 || !b.GetHasNext() {
			t.Errorf("%s: 应 %d 集、总时长 %d, 实际 %d 集、%d (batch %d hasNext %v)", vt, want, sum, len(b.GetItems()), b.GetTotalDurationSec(), b.GetBatch(), b.GetHasNext())
		}
	}
	if todayBatchOf(rows, dayStart, "s", todayMaxBatch, 5).GetHasNext() {
		t.Error("到上限的那一批不该还能换")
	}
}

// ---- 音声页: 入口条 / 接着听 / 栏目都等于用给出的条件调 QueryVoices ----

func homeFixture() *fakeVoiceSources {
	f := voiceFixture()
	f.series = []VoiceSeries{
		{Name: "没开始", Author: "A", IDs: []int64{5, 8}},
		{Name: "听完了", IDs: []int64{1, 6}},
		{Name: "听到一半", Studio: "步非烟", Author: "A", IDs: []int64{6, 9}},
		{Name: "有低分", IDs: []int64{2, 3}},
		{Name: "跨库", Author: "B", IDs: []int64{901, 902, 7}}, // 902: 另一库、没有记录
	}
	return f
}

func homeService(f *fakeVoiceSources) *VoiceQueryService {
	svc := NewVoiceQueryService(f.sources())
	svc.now = func() time.Time { return time.Date(2026, 12, 13, 3, 0, 0, 0, time.UTC) }
	return svc
}

func reqOf(tg *libraryv1.VoiceQueryTarget) *libraryv1.QueryVoicesRequest {
	return &libraryv1.QueryVoicesRequest{Filter: tg.GetFilter(), Order: tg.GetOrder(), Seed: tg.Seed}
}

func itemIDs(items []*libraryv1.VoiceItem) []int64 {
	out := make([]int64, 0, len(items))
	for _, it := range items {
		out = append(out, it.GetMediaId())
	}
	return out
}

func TestGetVoiceHome_入口条每格等于用那一格的条件调列表的总数(t *testing.T) {
	svc := homeService(homeFixture())
	home, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})
	if err != nil {
		t.Fatal(err)
	}
	opts, err := svc.GetVoiceFilterOptions(context.Background(), "audio_drama")
	if err != nil {
		t.Fatal(err)
	}
	var keys []libraryv1.VoiceHomeEntryKey
	for _, e := range home.GetEntries() {
		keys = append(keys, e.GetKey())
		tg := e.GetTarget()
		switch tg.GetKind() {
		case libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY:
			_, total, _ := queryAll(t, svc, reqOf(tg.GetQuery()))
			if total != e.GetCount() {
				t.Errorf("%s: 数字 %d ≠ 用它的条件调列表的 total %d", e.GetKey(), e.GetCount(), total)
			}
		case libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_PICKER:
			n := len(opts.GetAuthors())
			if tg.GetPicker() == libraryv1.VoiceHomePicker_VOICE_HOME_PICKER_TAG {
				n = len(opts.GetTags())
			}
			if int64(n) != e.GetCount() {
				t.Errorf("%s: 数字 %d ≠ 筛选项那一组的项数 %d", e.GetKey(), e.GetCount(), n)
			}
		case libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_SERIES_LIST:
			if e.GetCount() != 5 {
				t.Errorf("系列数应 = 系列清单的条数 5, 实际 %d", e.GetCount())
			}
		default:
			t.Errorf("%s: 没有目标", e.GetKey())
		}
	}
	if !slices.Equal(keys, homeEntryOrder) {
		t.Fatalf("入口条顺序不对: %v", keys)
	}
	// 夹具的绝对值 (阳性对照): 全部 = 10 − 2 星的 2、10 − 1 星的 4 = 7; 没听过 = {3,5,7,8,9} (10 是 2 星); 收藏 {1,3,6}; 高分 {1,3,8}
	want := map[libraryv1.VoiceHomeEntryKey]int64{
		libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_ALL: 7, libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_UNPLAYED: 5,
		libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_FAVORITES: 3, libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_HIGHLY_RATED: 3,
		libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_AUTHORS: 3, libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_TAGS: 3,
	}
	for _, e := range home.GetEntries() {
		if w, ok := want[e.GetKey()]; ok && w != e.GetCount() {
			t.Errorf("%s: 应 %d, 实际 %d", e.GetKey(), w, e.GetCount())
		}
	}
}

func TestGetVoiceHome_接着听等于听了一半按最近听过的前几集(t *testing.T) {
	svc := homeService(homeFixture())
	home, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})
	if err != nil {
		t.Fatal(err)
	}
	c := home.GetContinueListening()
	ids, total, _ := queryAll(t, svc, reqOf(c.GetAll()))
	if !slices.Equal(itemIDs(c.GetItems()), ids[:min(continueLimit, len(ids))]) || c.GetTotal() != total {
		t.Fatalf("接着听 %v (total %d) 应 = 列表前几集 %v (total %d)", itemIDs(c.GetItems()), c.GetTotal(), ids, total)
	}
	// 阳性对照: 听了一半的是 2 (1 分钟前) 与 4 (9 分钟前), 低分也照列 (非随机顺序)
	if !slices.Equal(itemIDs(c.GetItems()), []int64{2, 4}) || c.GetItems()[0].GetProgress() == nil {
		t.Fatalf("应 [2 4] 且带进度, 实际 %v", itemIDs(c.GetItems()))
	}
}

func TestGetVoiceHome_栏目等于用全部的条件与种子调列表的开头_同种子同一组_换种子换(t *testing.T) {
	f := homeFixture()
	// 多放些没听过的短音声, 让随机抽样看得出差别
	for id := int64(20); id < 40; id++ {
		f.entries = append(f.entries, VoiceEntry{ID: id, DurationSec: 600, TagIDs: []int64{4}})
	}
	svc := homeService(f)
	seed := "fixed-seed"
	home, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama", Seed: &seed})
	if err != nil {
		t.Fatal(err)
	}
	if home.GetSeed() != seed {
		t.Fatalf("应回传种子, 实际 %q", home.GetSeed())
	}
	var kinds []libraryv1.VoiceHomeShelfKind
	for _, sh := range home.GetShelves() {
		kinds = append(kinds, sh.GetKind())
		if sh.GetKind() == libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNFINISHED_SERIES {
			continue
		}
		ids, total, _ := queryAll(t, svc, reqOf(sh.GetAll().GetQuery()))
		if !slices.Equal(itemIDs(sh.GetItems()), ids[:min(shelfItemLimit, len(ids))]) || sh.GetTotal() != total {
			t.Errorf("%s: 栏目 %v (total %d) 应 = 列表开头 %v (total %d)", sh.GetKind(), itemIDs(sh.GetItems()), sh.GetTotal(), ids, total)
		}
		for _, it := range sh.GetItems() {
			if s := it.GetMyRating(); s == 1 || s == 2 {
				t.Errorf("%s: 出了 %d 星的 %d", sh.GetKind(), s, it.GetMediaId())
			}
		}
	}
	// 夹具有高分、有没听完的系列 ⇒ 固定三条, 不补标签
	wantKinds := []libraryv1.VoiceHomeShelfKind{libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNPLAYED_SHORT,
		libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_HIGHLY_RATED, libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNFINISHED_SERIES}
	if !slices.Equal(kinds, wantKinds) {
		t.Fatalf("栏目应 %v, 实际 %v", wantKinds, kinds)
	}
	short := home.GetShelves()[0]
	if short.GetMaxDurationSec() != 1800 || !slices.Equal(short.GetAll().GetQuery().GetFilter().GetDurations(), shelfShortDurations) {
		t.Fatalf("「没听过 · 短的」应是 30 分钟以内、两档多选, 实际 %d %v", short.GetMaxDurationSec(), short.GetAll().GetQuery().GetFilter().GetDurations())
	}

	again, _ := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama", Seed: &seed})
	if !slices.Equal(itemIDs(again.GetShelves()[0].GetItems()), itemIDs(short.GetItems())) {
		t.Fatal("同一种子应抽出同一组")
	}
	other, _ := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})
	if other.GetSeed() == "" || other.GetSeed() == seed || slices.Equal(itemIDs(other.GetShelves()[0].GetItems()), itemIDs(short.GetItems())) {
		t.Fatalf("不给种子应生成新种子、抽出另一组: %q %v", other.GetSeed(), itemIDs(other.GetShelves()[0].GetItems()))
	}
	// 今天的一批不随栏目的种子变
	if !slices.Equal(itemIDs(todayItems(other)), itemIDs(todayItems(home))) {
		t.Fatal("今天的一批不该随栏目种子变")
	}
}

func todayItems(h *libraryv1.GetVoiceHomeResponse) []*libraryv1.VoiceItem {
	var out []*libraryv1.VoiceItem
	for _, it := range h.GetToday().GetItems() {
		out = append(out, it.GetItem())
	}
	return out
}

func TestGetVoiceHome_没听完的系列(t *testing.T) {
	svc := homeService(homeFixture())
	home, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})
	if err != nil {
		t.Fatal(err)
	}
	var sh *libraryv1.VoiceHomeShelf
	for _, s := range home.GetShelves() {
		if s.GetKind() == libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNFINISHED_SERIES {
			sh = s
		}
	}
	if sh == nil || sh.GetAll() != nil || len(sh.GetItems()) != 0 {
		t.Fatalf("应有系列栏目、没有「全部」、items 为空: %+v", sh)
	}
	// 没开始的、全听完的、有低分的都不算; 跨库的系列里另一库那一集 (901) 的记录也算
	got := map[string]*libraryv1.VoiceSeriesProgress{}
	for _, s := range sh.GetSeries() {
		got[s.GetName()] = s
	}
	if len(got) != 2 || sh.GetTotal() != 2 {
		t.Fatalf("应只有「听到一半」「跨库」两个, 实际 %v (total %d)", got, sh.GetTotal())
	}
	half := got["听到一半"]
	if half.GetStudio() != "步非烟" || half.GetAuthor() != "A" || half.GetCompletedCount() != 1 || half.GetNextMediaId() != 9 ||
		!slices.Equal(itemIDs(half.GetEpisodes()), []int64{6, 9}) || half.GetEpisodes()[0].GetProgress() == nil || half.GetEpisodes()[1].GetProgress() != nil {
		t.Fatalf("「听到一半」不对: %+v", half)
	}
	cross := got["跨库"]
	if cross.GetCompletedCount() != 1 || cross.GetNextMediaId() != 902 || !slices.Equal(itemIDs(cross.GetEpisodes()), []int64{901, 902, 7}) || !cross.GetEpisodes()[0].GetFavorited() || cross.GetEpisodes()[0].GetMyRating() != 5 {
		t.Fatalf("「跨库」不对: %+v", cross)
	}
}

func TestGetVoiceHome_新用户_栏目不够时用标签补(t *testing.T) {
	f := homeFixture()
	f.progress, f.marks = nil, VoiceMarks{}
	for id := int64(20); id < 40; id++ { // 标签 4 有 20 集, 标签 5 有 10 集, 其余标签不到 6 集
		tag := int64(4)
		if id >= 30 {
			tag = 5
		}
		f.entries = append(f.entries, VoiceEntry{ID: id, DurationSec: 2400, TagIDs: []int64{tag}})
	}
	svc := homeService(f)
	home, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})
	if err != nil {
		t.Fatal(err)
	}
	var kinds []libraryv1.VoiceHomeShelfKind
	tags := map[int64]bool{}
	for _, sh := range home.GetShelves() {
		kinds = append(kinds, sh.GetKind())
		if sh.GetKind() == libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_TAG {
			tags[sh.GetTagId()] = true
			if got := sh.GetAll().GetQuery().GetFilter().GetTagIds(); !slices.Equal(got, []int64{sh.GetTagId()}) {
				t.Errorf("标签栏目的条件应是那一个标签, 实际 %v", got)
			}
		}
	}
	tagKind := libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_TAG
	if !slices.Equal(kinds, []libraryv1.VoiceHomeShelfKind{libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNPLAYED_SHORT, tagKind, tagKind}) {
		t.Fatalf("新用户应是「没听过 · 短的」+ 两条标签, 实际 %v", kinds)
	}
	// 至少 6 集的标签: 1 (1,2,5,8 不够)… 只有 4 与 5 够
	if !tags[4] || !tags[5] {
		t.Fatalf("应补标签 4 与 5, 实际 %v", tags)
	}
	if len(home.GetContinueListening().GetItems()) != 0 || home.GetContinueListening().GetTotal() != 0 {
		t.Fatal("新用户接着听应为空")
	}
	if len(home.GetToday().GetItems()) != 5 {
		t.Fatalf("今天的一批应 5 集, 实际 %d", len(home.GetToday().GetItems()))
	}
}

func TestGetVoiceHome_参数不合法_素材取不到(t *testing.T) {
	svc := homeService(homeFixture())
	long := string(make([]byte, 65))
	empty := ""
	for name, req := range map[string]*libraryv1.GetVoiceHomeRequest{
		"没给库":      {},
		"批次为负":     {VoiceType: "audio_drama", Batch: -1},
		"批次超上限":    {VoiceType: "audio_drama", Batch: todayMaxBatch + 1},
		"时区认不出":    {VoiceType: "audio_drama", TimeZone: "Nowhere/City"},
		"种子为空":     {VoiceType: "audio_drama", Seed: &empty},
		"种子太长":     {VoiceType: "audio_drama", Seed: &long},
		"时区 Local": {VoiceType: "audio_drama", TimeZone: "Local"},
	} {
		if _, err := svc.GetVoiceHome(context.Background(), "u1", req); !errors.Is(err, ErrBadVoiceQuery) {
			t.Errorf("%s: 应报参数错误, 实际 %v", name, err)
		}
	}
	if _, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama", Batch: todayMaxBatch}); err != nil {
		t.Errorf("上限那一批应可取: %v", err)
	}
	f := homeFixture()
	f.err = errors.New("media 挂了")
	if _, err := homeService(f).GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"}); err == nil || errors.Is(err, ErrBadVoiceQuery) {
		t.Fatalf("素材取不到应整个失败 (不是参数错误), 实际 %v", err)
	}
}

func TestGetVoiceHome_日期按时区_今天的一批按当地日期换(t *testing.T) {
	svc := homeService(homeFixture())
	svc.now = func() time.Time { return time.Date(2026, 12, 13, 16, 30, 0, 0, time.UTC) }
	tk, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})
	if err != nil {
		t.Fatal(err)
	}
	utc, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama", TimeZone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	if tk.GetDate() != "2026-12-14" || tk.GetTimeZone() != "Asia/Tokyo" || utc.GetDate() != "2026-12-13" || utc.GetTimeZone() != "UTC" {
		t.Fatalf("日期不对: %s %s / %s %s", tk.GetDate(), tk.GetTimeZone(), utc.GetDate(), utc.GetTimeZone())
	}
	if slices.Equal(itemIDs(todayItems(tk)), itemIDs(todayItems(utc))) {
		t.Fatal("当地日期不同, 今天的一批应不同")
	}
}

func TestVoiceHomeAPI_缺调用者与参数错误(t *testing.T) {
	api := NewLibraryAPI(nil, homeService(homeFixture()))
	if _, err := api.GetVoiceHome(context.Background(), connect.NewRequest(&libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("缺调用者应 unauthenticated, 实际 %v", err)
	}
	req := connect.NewRequest(&libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama", TimeZone: "Nowhere/City"})
	req.Header().Set(MetadataKeyUserID, "00000000-0000-0000-0000-000000000001")
	if _, err := api.GetVoiceHome(context.Background(), req); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("坏时区应 invalid_argument, 实际 %v", err)
	}
}

func TestGetVoiceHome_补位也挑作者_条件是那一位(t *testing.T) {
	f := homeFixture()
	f.progress, f.marks = nil, VoiceMarks{}
	for id := int64(40); id < 47; id++ { // 作者 D 有 7 集; 没有哪个标签够 6 集
		f.entries = append(f.entries, VoiceEntry{ID: id, DurationSec: 2400, Authors: []string{"D"}})
	}
	home, err := homeService(f).GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})
	if err != nil {
		t.Fatal(err)
	}
	var authors []*libraryv1.VoiceHomeShelf
	for _, sh := range home.GetShelves() {
		switch sh.GetKind() {
		case libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_AUTHOR:
			authors = append(authors, sh)
		case libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_TAG:
			t.Fatalf("没有够 6 集的标签, 不该补标签栏目: %v", sh)
		}
	}
	if len(authors) != 1 || authors[0].GetAuthor() != "D" || authors[0].GetAll().GetQuery().GetFilter().GetAuthor() != "D" ||
		authors[0].GetTotal() != 7 || len(authors[0].GetItems()) != shelfItemLimit {
		t.Fatalf("应补一条作者 D 的栏目 (7 集, 抽 %d 集), 实际 %v", shelfItemLimit, authors)
	}
}
