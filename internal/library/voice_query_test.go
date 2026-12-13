package library

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// ---- 假素材 ----

type fakeVoiceSources struct {
	entries  []VoiceEntry
	series   []VoiceSeries // 原样作为这一库的系列清单 (测试只用 audio_drama)
	progress []VoiceProgress
	marks    VoiceMarks
	err      error
	asked    string
}

func (f *fakeVoiceSources) ListVoiceCatalog(_ context.Context, vt string) (VoiceCatalog, error) {
	f.asked = vt
	if f.err != nil {
		return VoiceCatalog{}, f.err
	}
	// 真实的 media 只给这一库的; 假实现照样按库筛 (测试数据里 id 9xx 是另一库)
	var out []VoiceEntry
	for _, e := range f.entries {
		if (vt == "audio_drama") == (e.ID < 900) {
			out = append(out, e)
		}
	}
	var series []VoiceSeries
	if vt == "audio_drama" {
		series = f.series
	}
	return VoiceCatalog{Entries: out, Series: series}, nil
}
func (f *fakeVoiceSources) ListVoiceProgress(context.Context) ([]VoiceProgress, error) {
	return f.progress, nil
}
func (f *fakeVoiceSources) ListVoiceMarks(context.Context) (VoiceMarks, error) { return f.marks, nil }

func (f *fakeVoiceSources) sources() VoiceSources {
	return VoiceSources{Catalog: f, Progress: f, Marks: f}
}

var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func played(id int64, completed bool, minutesAgo int) VoiceProgress {
	return VoiceProgress{MediaID: id, Progress: &historyv1.EpisodeProgress{Episode: 1, IsCompleted: completed, WatchDuration: 10},
		PlayedAt: t0.Add(-time.Duration(minutesAgo) * time.Minute)}
}

// voiceFixture 十集音声 + 一集别的库 (901, 有我的记录也不该出现)。
//
//	id  时长   入库  作者        标签   系列  记录          评分  收藏
//	1   600    10   A           1,2    是    听完 (5 分钟前)  5     是
//	2   900    20   A、B        1      是    听一半 (1 分钟前) 2     -
//	3   1799   30   B           -      -     -              4     是
//	4   1800   40   C           2      -     听一半 (9 分钟前) 1     -
//	5   3599   50   A           1,2,3  是    -              3     -
//	6   3600   60   -           -      -     听完 (3 分钟前)  -     是
//	7   0      70   B           3      -     -              -     -
//	8   5000   80   C、A         1      是    -              5     -
//	9   1200   80   B           -      -     -              -     -
//	10  300    0    A           2      -     -              2     -
func voiceFixture() *fakeVoiceSources {
	e := func(id int64, dur int32, created int64, authors []string, tags []int64, series bool) VoiceEntry {
		return VoiceEntry{ID: id, DurationSec: dur, CreatedUnix: created, Authors: authors, TagIDs: tags, InSeries: series}
	}
	return &fakeVoiceSources{
		entries: []VoiceEntry{
			e(1, 600, 10, []string{"A"}, []int64{1, 2}, true),
			e(2, 900, 20, []string{"A", "B"}, []int64{1}, true),
			e(3, 1799, 30, []string{"B"}, nil, false),
			e(4, 1800, 40, []string{"C"}, []int64{2}, false),
			e(5, 3599, 50, []string{"A"}, []int64{1, 2, 3}, true),
			e(6, 3600, 60, nil, nil, false),
			e(7, 0, 70, []string{"B"}, []int64{3}, false),
			e(8, 5000, 80, []string{"C", "A"}, []int64{1}, true),
			e(9, 1200, 80, []string{"B"}, nil, false),
			e(10, 300, 0, []string{"A"}, []int64{2}, false),
			e(901, 600, 10, []string{"A"}, []int64{1}, false),
		},
		progress: []VoiceProgress{played(1, true, 5), played(2, false, 1), played(4, false, 9), played(6, true, 3), played(901, true, 0)},
		marks: VoiceMarks{
			Favorited:           map[int64]bool{1: true, 3: true, 6: true, 901: true},
			Stars:               map[int64]int32{1: 5, 2: 2, 3: 4, 4: 1, 5: 3, 8: 5, 10: 2, 901: 5},
			NotRecommendedStars: favoriteNotRecommended(),
		},
	}
}

// favoriteNotRecommended favorite 现行的「不再推荐」档位 (1–2 星) 的替身。档位来自 favorite 的 ListMarks.levels,
// library 只照用; 换一组档位行为跟着变由 TestNotRecommended_档位来自favorite_不写死 守着。
func favoriteNotRecommended() map[int32]bool { return map[int32]bool{1: true, 2: true} }

func adFilter() *libraryv1.VoiceFilter { return &libraryv1.VoiceFilter{VoiceType: "audio_drama"} }

func queryAll(t *testing.T, svc *VoiceQueryService, req *libraryv1.QueryVoicesRequest) (ids []int64, total int64, seed string) {
	t.Helper()
	req.Limit = 3 // 小页, 逼出翻页
	cursor := ""
	for range 20 {
		req.Cursor = cursor
		resp, err := svc.QueryVoices(context.Background(), req)
		if err != nil {
			t.Fatalf("QueryVoices: %v", err)
		}
		for _, it := range resp.GetItems() {
			ids = append(ids, it.GetMediaId())
		}
		total, seed = resp.GetTotal(), resp.GetSeed()
		if resp.GetNextCursor() == "" {
			return ids, total, seed
		}
		cursor = resp.GetNextCursor()
		if req.Seed != nil {
			req.Seed = nil // 翻页可以不带种子 (沿用 cursor 里的)
		}
	}
	t.Fatal("翻页没有结束")
	return nil, 0, ""
}

func sorted(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return out
}

// ---- 条件 ----

func TestQueryVoices_每个条件与叠加(t *testing.T) {
	svc := NewVoiceQueryService(voiceFixture().sources())
	ad := libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC // 不排除低分的顺序, 看纯条件
	cases := []struct {
		name string
		f    *libraryv1.VoiceFilter
		want []int64
	}{
		{"不加条件 (阳性对照: 另一库的 901 不在)", adFilter(), []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{"标签 AND", &libraryv1.VoiceFilter{VoiceType: "audio_drama", TagIds: []int64{2, 1, 2}}, []int64{1, 5}},
		{"没有标签", &libraryv1.VoiceFilter{VoiceType: "audio_drama", NoTags: true}, []int64{3, 6, 9}},
		{"作者整名", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Author: "B"}, []int64{2, 3, 7, 9}},
		{"系列里的", &libraryv1.VoiceFilter{VoiceType: "audio_drama", SeriesKind: libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_IN_SERIES}, []int64{1, 2, 5, 8}},
		{"单篇", &libraryv1.VoiceFilter{VoiceType: "audio_drama", SeriesKind: libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_SINGLE}, []int64{3, 4, 6, 7, 9, 10}},
		{"没听过", &libraryv1.VoiceFilter{VoiceType: "audio_drama", ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED}, []int64{3, 5, 7, 8, 9, 10}},
		{"听了一半", &libraryv1.VoiceFilter{VoiceType: "audio_drama", ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_IN_PROGRESS}, []int64{2, 4}},
		{"听完", &libraryv1.VoiceFilter{VoiceType: "audio_drama", ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_COMPLETED}, []int64{1, 6}},
		{"5 星", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_FIVE}, []int64{1, 8}},
		{"4 星以上", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_FOUR}, []int64{1, 3, 8}},
		{"3 星以上", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_THREE}, []int64{1, 3, 5, 8}},
		{"没打分", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_UNRATED}, []int64{6, 7, 9}},
		{"15 分钟以内 (时长未知的 7 不算)", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Duration: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT}, []int64{1, 10}},
		{"15–30 (正好 900 秒算这一档)", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Duration: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_MEDIUM}, []int64{2, 3, 9}},
		{"30–60", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Duration: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_LONG}, []int64{4, 5}},
		{"1 小时以上", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Duration: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_VERY_LONG}, []int64{6, 8}},
		{"只看收藏", &libraryv1.VoiceFilter{VoiceType: "audio_drama", FavoritesOnly: true}, []int64{1, 3, 6}},
		{"叠加: 作者 A + 系列里的 + 没听过", &libraryv1.VoiceFilter{VoiceType: "audio_drama", Author: "A",
			SeriesKind: libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_IN_SERIES, ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED}, []int64{5, 8}},
		{"叠加: 标签 1 + 3 星以上 + 收藏", &libraryv1.VoiceFilter{VoiceType: "audio_drama", TagIds: []int64{1},
			Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_THREE, FavoritesOnly: true}, []int64{1}},
		{"另一库", &libraryv1.VoiceFilter{VoiceType: "hanmai"}, []int64{901}},
	}
	for _, c := range cases {
		ids, total, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: c.f, Order: ad})
		if !slices.Equal(sorted(ids), c.want) || total != int64(len(c.want)) || len(ids) != len(c.want) {
			t.Errorf("%s: 应 %v (total %d), 实际 %v (total %d)", c.name, c.want, len(c.want), ids, total)
		}
	}
}

// ---- 顺序 ----

func TestQueryVoices_各顺序的并列与空值位置(t *testing.T) {
	svc := NewVoiceQueryService(voiceFixture().sources())
	cases := []struct {
		order libraryv1.VoiceOrder
		want  []int64
	}{
		// 入库倒序, 同一时刻 (8 与 9 都是 80) id 倒序; 不知道入库时刻的 10 排最后
		{libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC, []int64{9, 8, 7, 6, 5, 4, 3, 2, 1, 10}},
		// 时长短到长, 时长未知的 7 最后
		{libraryv1.VoiceOrder_VOICE_ORDER_DURATION_ASC, []int64{10, 1, 2, 9, 3, 4, 5, 6, 8, 7}},
		// 星数倒序, 同分按最近入库 (8 晚于 1; 2 晚于 10), 没打分的 (按最近入库) 最后
		{libraryv1.VoiceOrder_VOICE_ORDER_MY_RATING_DESC, []int64{8, 1, 3, 5, 2, 10, 4, 9, 7, 6}},
		// 最近一次播放倒序, 没听过的按最近入库排在后面
		{libraryv1.VoiceOrder_VOICE_ORDER_LAST_PLAYED_DESC, []int64{2, 6, 1, 4, 9, 8, 7, 5, 3, 10}},
	}
	for _, c := range cases {
		ids, _, seed := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: adFilter(), Order: c.order})
		if !slices.Equal(ids, c.want) {
			t.Errorf("%s: 应 %v, 实际 %v", c.order, c.want, ids)
		}
		if seed != "" {
			t.Errorf("%s: 非随机顺序不该给种子, 实际 %q", c.order, seed)
		}
	}
}

func TestQueryVoices_随机_默认_不出低分_同种子稳定_翻页不重不漏(t *testing.T) {
	svc := NewVoiceQueryService(voiceFixture().sources())
	// 不给顺序 = 随机; 1–2 星的 2 / 4 / 10 不出现, total 也不算它们
	ids, total, seed := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: adFilter()})
	want := []int64{1, 3, 5, 6, 7, 8, 9}
	if !slices.Equal(sorted(ids), want) || total != int64(len(want)) || len(ids) != len(want) {
		t.Fatalf("随机应恰好是 %v (不重不漏, total 一致), 实际 %v total %d", want, ids, total)
	}
	if seed == "" {
		t.Fatal("没给种子时应由服务端生成并返回")
	}
	again, _, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: adFilter(), Seed: &seed})
	if !slices.Equal(again, ids) {
		t.Fatalf("同一种子应同一顺序: %v vs %v", ids, again)
	}
	other := "another-seed"
	diff, _, gotSeed := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: adFilter(), Seed: &other})
	if gotSeed != other || slices.Equal(diff, ids) || !slices.Equal(sorted(diff), want) {
		t.Fatalf("换种子应换顺序但集合不变: %v vs %v (种子 %q)", ids, diff, gotSeed)
	}
	// 选了评分档: 按那一档 (这里「没打分」), 不再按随机的规则排除
	unrated, total2, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama",
		Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_UNRATED}})
	if !slices.Equal(sorted(unrated), []int64{6, 7, 9}) || total2 != 3 {
		t.Fatalf("随机 + 没打分应是 6/7/9, 实际 %v total %d", unrated, total2)
	}
	// 别的顺序照常列出低分的
	ad, _, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: adFilter(), Order: libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC})
	if len(ad) != 10 {
		t.Fatalf("最近入库应列出全部 10 集, 实际 %v", ad)
	}
}

// 翻页途中我的记录变了 (把下一页的某集打成 1 星): 那一集退出列表, 其余的不重不漏。
func TestQueryVoices_随机翻页途中记录变化不重复不跳过(t *testing.T) {
	src := voiceFixture()
	svc := NewVoiceQueryService(src.sources())
	seed := "s"
	full, _, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: adFilter(), Seed: &seed})

	p1, err := svc.QueryVoices(context.Background(), &libraryv1.QueryVoicesRequest{Filter: adFilter(), Seed: &seed, Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	gone := full[4]
	src.marks.Stars[gone] = 1
	var rest []int64
	cursor := p1.GetNextCursor()
	for cursor != "" {
		p, err := svc.QueryVoices(context.Background(), &libraryv1.QueryVoicesRequest{Filter: adFilter(), Cursor: cursor, Limit: 3})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range p.GetItems() {
			rest = append(rest, it.GetMediaId())
		}
		cursor = p.GetNextCursor()
	}
	var want []int64
	for _, id := range full[3:] {
		if id != gone {
			want = append(want, id)
		}
	}
	if !slices.Equal(rest, want) {
		t.Fatalf("后面几页应是 %v (去掉刚打 1 星的 %d), 实际 %v", want, gone, rest)
	}
}

// ---- 参数校验 ----

func TestQueryVoices_参数不合法(t *testing.T) {
	svc := NewVoiceQueryService(voiceFixture().sources())
	ctx := context.Background()
	seed := "x"
	long := string(make([]byte, 65))
	p1, err := svc.QueryVoices(ctx, &libraryv1.QueryVoicesRequest{Filter: adFilter(), Seed: &seed, Limit: 2})
	if err != nil || p1.GetNextCursor() == "" {
		t.Fatalf("准备第一页失败: %v", err)
	}
	tooMany := make([]int64, 21)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	other := "y"
	cases := map[string]*libraryv1.QueryVoicesRequest{
		"没给库":       {Filter: &libraryv1.VoiceFilter{}},
		"没给条件":      {},
		"标签与没有标签":   {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", TagIds: []int64{1}, NoTags: true}},
		"标签超过 20 个": {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", TagIds: tooMany}},
		"标签 id 非正":  {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", TagIds: []int64{0}}},
		"作者太长":      {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", Author: string(make([]byte, 256))}},
		"状态不认识":     {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", ListenStatus: 9}},
		"评分档不认识":    {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", Rating: 9}},
		"时长档不认识":    {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", Duration: 9}},
		"系列不认识":     {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", SeriesKind: 9}},
		"顺序不认识":     {Filter: adFilter(), Order: 9},
		"limit 超上限":  {Filter: adFilter(), Limit: 51},
		"limit 为负":   {Filter: adFilter(), Limit: -1},
		"种子给了非随机顺序": {Filter: adFilter(), Order: libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC, Seed: &seed},
		"种子过长":      {Filter: adFilter(), Seed: &long},
		"坏游标":       {Filter: adFilter(), Cursor: "@@@"},
		"游标换了条件":    {Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", FavoritesOnly: true}, Cursor: p1.GetNextCursor()},
		"游标换了顺序":    {Filter: adFilter(), Order: libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC, Cursor: p1.GetNextCursor()},
		"种子与游标不一致":  {Filter: adFilter(), Seed: &other, Cursor: p1.GetNextCursor()},
	}
	for name, req := range cases {
		if _, err := svc.QueryVoices(ctx, req); !errors.Is(err, ErrBadVoiceQuery) {
			t.Errorf("%s: 应 ErrBadVoiceQuery, 实际 %v", name, err)
		}
	}
	// 阳性对照: 同一查询的游标能接着用, 换页大小也行 (键集翻页)
	if _, err := svc.QueryVoices(ctx, &libraryv1.QueryVoicesRequest{Filter: adFilter(), Seed: &seed, Cursor: p1.GetNextCursor(), Limit: 5}); err != nil {
		t.Fatalf("同一查询的游标应可用: %v", err)
	}
}

func TestQueryVoices_素材取不到整个失败(t *testing.T) {
	src := voiceFixture()
	src.err = errors.New("media 挂了")
	svc := NewVoiceQueryService(src.sources())
	if _, err := svc.QueryVoices(context.Background(), &libraryv1.QueryVoicesRequest{Filter: adFilter()}); err == nil || errors.Is(err, ErrBadVoiceQuery) {
		t.Fatalf("素材取不到应原样报错, 实际 %v", err)
	}
	if _, err := svc.GetVoiceFilterOptions(context.Background(), "audio_drama"); err == nil {
		t.Fatal("筛选项: 素材取不到应报错")
	}
}

// ---- 每一行的我的状态 ----

func TestQueryVoices_每一行带我的状态(t *testing.T) {
	svc := NewVoiceQueryService(voiceFixture().sources())
	resp, err := svc.QueryVoices(context.Background(), &libraryv1.QueryVoicesRequest{Filter: adFilter(),
		Order: libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	by := map[int64]*libraryv1.VoiceItem{}
	for _, it := range resp.GetItems() {
		by[it.GetMediaId()] = it
	}
	if it := by[1]; it.GetMyRating() != 5 || !it.GetFavorited() || !it.GetProgress().GetIsCompleted() {
		t.Errorf("1: 应 5 星、收藏、听完, 实际 %+v", it)
	}
	if it := by[9]; it.GetMyRating() != 0 || it.GetFavorited() || it.GetProgress() != nil {
		t.Errorf("9: 应没打分、没收藏、没有进度, 实际 %+v", it)
	}
}

// ---- 筛选项 ----

// ⭐ 每个部数 = 只用那一个条件、不给顺序 (默认) 调列表的 total —— 逐项真调一次列表对照。
func TestVoiceFilterOptions_部数等于只用那一个条件的列表总数(t *testing.T) {
	svc := NewVoiceQueryService(voiceFixture().sources())
	ctx := context.Background()
	opts, err := svc.GetVoiceFilterOptions(ctx, "audio_drama")
	if err != nil {
		t.Fatal(err)
	}
	totalOf := func(f *libraryv1.VoiceFilter) int32 {
		f.VoiceType = "audio_drama"
		resp, err := svc.QueryVoices(ctx, &libraryv1.QueryVoicesRequest{Filter: f})
		if err != nil {
			t.Fatal(err)
		}
		return int32(resp.GetTotal())
	}
	check := func(name string, got int32, f *libraryv1.VoiceFilter) {
		t.Helper()
		if want := totalOf(f); got != want {
			t.Errorf("%s: 部数 %d, 列表 total %d", name, got, want)
		}
	}
	check("total", opts.GetTotal(), &libraryv1.VoiceFilter{})
	if opts.GetTotal() != 7 {
		t.Errorf("默认顺序 (随机) 的 total 应是 7 (不算 1–2 星), 实际 %d", opts.GetTotal())
	}
	if opts.GetOrders()[0] != libraryv1.VoiceOrder_VOICE_ORDER_RANDOM || len(opts.GetOrders()) != 5 {
		t.Errorf("顺序应 5 个且第一个是随机, 实际 %v", opts.GetOrders())
	}
	var tagIDs []int64
	for _, tc := range opts.GetTags() {
		tagIDs = append(tagIDs, tc.GetTagId())
		check("标签", tc.GetCount(), &libraryv1.VoiceFilter{TagIds: []int64{tc.GetTagId()}})
	}
	if !slices.Equal(sorted(tagIDs), []int64{1, 2, 3}) {
		t.Errorf("在用标签应是 1/2/3 (另一库的不算), 实际 %v", tagIDs)
	}
	check("没有标签", opts.GetUntaggedCount(), &libraryv1.VoiceFilter{NoTags: true})
	var names []string
	for _, a := range opts.GetAuthors() {
		names = append(names, a.GetName())
		check("作者 "+a.GetName(), a.GetCount(), &libraryv1.VoiceFilter{Author: a.GetName()})
	}
	if !slices.Equal(names, []string{"A", "B", "C"}) {
		t.Errorf("作者应按部数倒序、同数按名字 (A 3 / B 3 / C 1), 实际 %v", names)
	}
	for _, k := range opts.GetSeriesKinds() {
		check("系列 "+k.GetKind().String(), k.GetCount(), &libraryv1.VoiceFilter{SeriesKind: k.GetKind()})
	}
	for _, s := range opts.GetListenStatuses() {
		check("状态 "+s.GetStatus().String(), s.GetCount(), &libraryv1.VoiceFilter{ListenStatus: s.GetStatus()})
	}
	for _, r := range opts.GetRatings() {
		check("评分 "+r.GetRange().String(), r.GetCount(), &libraryv1.VoiceFilter{Rating: r.GetRange()})
	}
	for _, d := range opts.GetDurations() {
		check("时长 "+d.GetRange().String(), d.GetCount(), &libraryv1.VoiceFilter{Duration: d.GetRange()})
	}
	check("收藏", opts.GetFavoriteCount(), &libraryv1.VoiceFilter{FavoritesOnly: true})

	if len(opts.GetSeriesKinds()) != 2 || len(opts.GetListenStatuses()) != 3 || len(opts.GetRatings()) != 4 || len(opts.GetDurations()) != 4 {
		t.Errorf("固定项的个数不对: %d/%d/%d/%d", len(opts.GetSeriesKinds()), len(opts.GetListenStatuses()), len(opts.GetRatings()), len(opts.GetDurations()))
	}
	d := opts.GetDurations()
	if d[0].GetMinSeconds() != 0 || d[0].GetMaxSeconds() != 900 || d[3].GetMinSeconds() != 3600 || d[3].GetMaxSeconds() != 0 {
		t.Errorf("时长档边界不对: %+v", d)
	}
	if _, err := svc.GetVoiceFilterOptions(ctx, ""); !errors.Is(err, ErrBadVoiceQuery) {
		t.Errorf("没给库应 ErrBadVoiceQuery, 实际 %v", err)
	}
}

// ---- API: 身份与错误映射 ----

func TestVoiceQueryAPI_缺调用者与参数错误(t *testing.T) {
	api := NewLibraryAPI(nil, NewVoiceQueryService(voiceFixture().sources()))
	ctx := context.Background()
	if _, err := api.QueryVoices(ctx, connect.NewRequest(&libraryv1.QueryVoicesRequest{Filter: adFilter()})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("缺调用者应 unauthenticated, 实际 %v", err)
	}
	if _, err := api.GetVoiceFilterOptions(ctx, connect.NewRequest(&libraryv1.GetVoiceFilterOptionsRequest{VoiceType: "audio_drama"})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("筛选项缺调用者应 unauthenticated, 实际 %v", err)
	}
	req := connect.NewRequest(&libraryv1.QueryVoicesRequest{Filter: &libraryv1.VoiceFilter{}})
	req.Header().Set(MetadataKeyUserID, "00000000-0000-0000-0000-000000000001")
	if _, err := api.QueryVoices(ctx, req); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("参数不合法应 invalid_argument, 实际 %v", err)
	}
	ok := connect.NewRequest(&libraryv1.QueryVoicesRequest{Filter: adFilter()})
	ok.Header().Set(MetadataKeyUserID, "00000000-0000-0000-0000-000000000001")
	if resp, err := api.QueryVoices(ctx, ok); err != nil || resp.Msg.GetTotal() != 7 {
		t.Fatalf("阳性对照: 应成功且 total 7, 实际 %v %v", resp, err)
	}
}
