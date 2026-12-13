package browse

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

type fakeVoiceHomeLib struct {
	libraryv1connect.LibraryServiceClient
	calls int
	req   *libraryv1.GetVoiceHomeRequest
	resp  *libraryv1.GetVoiceHomeResponse
}

func (f *fakeVoiceHomeLib) GetVoiceHome(_ context.Context, r *connect.Request[libraryv1.GetVoiceHomeRequest]) (*connect.Response[libraryv1.GetVoiceHomeResponse], error) {
	f.calls++
	f.req = r.Msg
	return connect.NewResponse(f.resp), nil
}

func homeParams() api.GetVoiceHomeParams {
	return api.GetVoiceHomeParams{VoiceType: api.VoiceTypeAudioDrama}
}

func TestVoiceHome_门禁与契约层面的参数错误在调library之前(t *testing.T) {
	lib := &fakeVoiceHomeLib{}
	h := &Handler{lib: lib}
	if _, err := h.GetVoiceHome(context.Background(), api.GetVoiceHomeRequestObject{Params: homeParams()}); code(t, err) != connect.CodeUnauthenticated {
		t.Fatalf("访客应 401, 实际 %v", err)
	}
	if _, err := h.GetVoiceHome(shared.WithPermissionSet(context.Background()), api.GetVoiceHomeRequestObject{Params: homeParams()}); code(t, err) != connect.CodePermissionDenied {
		t.Fatalf("无 content:adult 应 403, 实际 %v", err)
	}
	bad := map[string]api.GetVoiceHomeParams{
		"库不认识":  {VoiceType: "nope"},
		"库没给":   {},
		"时区空串":  {VoiceType: api.VoiceTypeAudioDrama, TimeZone: ptr("")},
		"批次为负":  {VoiceType: api.VoiceTypeAudioDrama, Batch: ptr(-1)},
		"批次超上限": {VoiceType: api.VoiceTypeAudioDrama, Batch: ptr(1000)},
	}
	for name, p := range bad {
		if _, err := h.GetVoiceHome(adultCtx(), api.GetVoiceHomeRequestObject{Params: p}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}
	if lib.calls != 0 {
		t.Fatalf("门禁 / 参数错误时不该调 library, 实际 %d 次", lib.calls)
	}
}

func homeLibFixture() *libraryv1.GetVoiceHomeResponse {
	seed := "shelf-seed"
	item := func(id int64, stars int32, fav bool, prog bool) *libraryv1.VoiceItem {
		it := &libraryv1.VoiceItem{MediaId: id, MyRating: stars, Favorited: fav}
		if prog {
			it.Progress = &historyv1.EpisodeProgress{Episode: 1, IsCompleted: true}
		}
		return it
	}
	ad := "audio_drama"
	return &libraryv1.GetVoiceHomeResponse{
		Date: "2026-12-13", TimeZone: "Asia/Tokyo", Seed: seed,
		Today: &libraryv1.VoiceTodayBatch{Batch: 2, HasNext: true, TotalDurationSec: 3600, Items: []*libraryv1.VoiceTodayItem{
			{Item: item(1, 0, false, false), TagIds: []int64{5, 6}, Reason: libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_UNPLAYED},
			{Item: item(7, 0, false, false), Reason: libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_UNPLAYED}, // 卡片取不到 → 跳过
			{Item: item(2, 5, true, true), Reason: libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_RATED},
			{Item: item(3, 0, false, true), Reason: libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_PLAYED_TODAY},
		}},
		ContinueListening: &libraryv1.VoiceContinue{Items: []*libraryv1.VoiceItem{item(4, 0, false, true)}, Total: 9,
			All: &libraryv1.VoiceQueryTarget{Filter: &libraryv1.VoiceFilter{VoiceType: ad, ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_IN_PROGRESS},
				Order: libraryv1.VoiceOrder_VOICE_ORDER_LAST_PLAYED_DESC}},
		Entries: []*libraryv1.VoiceHomeEntry{
			{Key: libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_ALL, Count: 580, Target: &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY,
				Query: &libraryv1.VoiceQueryTarget{Filter: &libraryv1.VoiceFilter{VoiceType: ad}}}},
			{Key: libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_HIGHLY_RATED, Count: 8, Target: &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY,
				Query: &libraryv1.VoiceQueryTarget{Filter: &libraryv1.VoiceFilter{VoiceType: ad, Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_FOUR}}}},
			{Key: libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_SERIES, Count: 109, Target: &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_SERIES_LIST}},
			{Key: libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_AUTHORS, Count: 30, Target: &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_PICKER,
				Picker: libraryv1.VoiceHomePicker_VOICE_HOME_PICKER_AUTHOR}},
			{Key: libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_TAGS, Count: 60, Target: &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_PICKER,
				Picker: libraryv1.VoiceHomePicker_VOICE_HOME_PICKER_TAG}},
		},
		Shelves: []*libraryv1.VoiceHomeShelf{
			{Kind: libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNPLAYED_SHORT, MaxDurationSec: 1800, Total: 190, Items: []*libraryv1.VoiceItem{item(5, 0, false, false)},
				All: &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY, Query: &libraryv1.VoiceQueryTarget{
					Filter: &libraryv1.VoiceFilter{VoiceType: ad, ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED,
						Durations: []libraryv1.VoiceDurationRange{libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT, libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_MEDIUM}},
					Order: libraryv1.VoiceOrder_VOICE_ORDER_RANDOM, Seed: &seed}}},
			{Kind: libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNFINISHED_SERIES, Total: 1, Series: []*libraryv1.VoiceSeriesProgress{
				{Name: "舅妈", Author: "小烟", Episodes: []*libraryv1.VoiceItem{item(8, 0, false, true), item(9, 0, false, false)}, CompletedCount: 1, NextMediaId: 9},
			}},
			{Kind: libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_TAG, TagId: 6, Total: 6, Items: []*libraryv1.VoiceItem{item(10, 0, false, false)}}, // 标签名取不到 → 整条不出
			{Kind: libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_TAG, TagId: 5, Total: 6, Items: []*libraryv1.VoiceItem{item(11, 0, false, false)},
				All: &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY, Query: &libraryv1.VoiceQueryTarget{
					Filter: &libraryv1.VoiceFilter{VoiceType: ad, TagIds: []int64{5}}, Order: libraryv1.VoiceOrder_VOICE_ORDER_RANDOM, Seed: &seed}}},
			{Kind: libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_AUTHOR, Author: "小烟", Total: 7, Items: []*libraryv1.VoiceItem{item(12, 0, false, false)},
				All: &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY, Query: &libraryv1.VoiceQueryTarget{
					Filter: &libraryv1.VoiceFilter{VoiceType: ad, Author: "小烟"}, Order: libraryv1.VoiceOrder_VOICE_ORDER_RANDOM, Seed: &seed}}},
		},
	}
}

func TestVoiceHome_转发参数_拼卡片_挂叫法(t *testing.T) {
	lib := &fakeVoiceHomeLib{resp: homeLibFixture()}
	h := &Handler{lib: lib, media: &client.MediaClients{Voice: fakeVoiceCards{missing: 7}, Tag: fakeVoiceTagNames{}}}
	p := homeParams()
	p.TimeZone, p.Batch, p.Seed = ptr("America/Los_Angeles"), ptr(2), ptr("abc")
	resp, err := h.GetVoiceHome(adultCtx(), api.GetVoiceHomeRequestObject{Params: p})
	if err != nil {
		t.Fatal(err)
	}
	if r := lib.req; r.GetVoiceType() != "audio_drama" || r.GetTimeZone() != "America/Los_Angeles" || r.GetBatch() != 2 || r.GetSeed() != "abc" {
		t.Fatalf("参数没原样转发: %+v", r)
	}
	home := resp.(api.GetVoiceHome200JSONResponse)
	if home.Date != "2026-12-13" || home.TimeZone != "Asia/Tokyo" || home.Seed != "shelf-seed" || home.VoiceType != api.VoiceTypeAudioDrama {
		t.Fatalf("顶层字段不对: %+v", home)
	}

	// 今天的一批
	tb := home.Today
	if tb.Title != "今天的一批" || tb.Batch != 2 || tb.NextBatch == nil || *tb.NextBatch != 3 || tb.TotalDurationSeconds != 3600 || tb.MeasureWord != "集" {
		t.Fatalf("今天的一批头部不对: %+v", tb)
	}
	var ids []int64
	var labels []string
	for _, it := range tb.Items {
		ids = append(ids, it.Card.MediaId)
		labels = append(labels, it.ReasonLabel)
	}
	if !slices.Equal(ids, []int64{1, 2, 3}) || !slices.Equal(labels, []string{"没听过", "你打过 5 星", "今天听过"}) {
		t.Fatalf("今天的一批应按顺序 [1 2 3] (7 没卡片跳过), 眉题 [没听过 你打过 5 星 今天听过], 实际 %v %v", ids, labels)
	}
	if tags := tb.Items[0].Tags; len(tags) != 1 || tags[0].Id != 5 || tags[0].Name != "纯爱" {
		t.Fatalf("标签应只给取得到名字的 5, 实际 %+v", tags)
	}
	if tb.Items[1].Tags == nil || len(tb.Items[1].Tags) != 0 || tb.Items[1].MyRating == nil || *tb.Items[1].MyRating != 5 || !tb.Items[1].IsFavorited || tb.Items[1].MyProgress == nil {
		t.Fatalf("没标签应是空数组, 我的状态应原样: %+v", tb.Items[1])
	}

	// 接着听
	c := home.ContinueListening
	if c.Title != "接着听" || c.Total != 9 || len(c.Items) != 1 || c.All.ListenStatus == nil || *c.All.ListenStatus != api.VoiceListenStatusInProgress ||
		c.All.Order == nil || *c.All.Order != api.VoiceQueryOrderLastPlayedDesc || c.All.VoiceType != api.VoiceTypeAudioDrama || c.All.Seed != nil {
		t.Fatalf("接着听不对: %+v", c)
	}

	// 入口条
	type ent struct {
		key       api.VoiceHomeEntryKey
		label, mw string
		count     int
		kind      api.VoiceHomeTargetKind
	}
	var got []ent
	for _, e := range home.Entries {
		got = append(got, ent{e.Key, e.Label, e.MeasureWord, e.Count, e.Target.Kind})
		if e.Target.VoiceType != api.VoiceTypeAudioDrama {
			t.Errorf("%s: target 应带库", e.Key)
		}
	}
	want := []ent{
		{api.VoiceHomeEntryKeyAll, "全部", "集", 580, api.VoiceHomeTargetKindQuery},
		{api.VoiceHomeEntryKeyHighlyRated, "高分", "集", 8, api.VoiceHomeTargetKindQuery},
		{api.VoiceHomeEntryKeySeries, "系列", "个", 109, api.VoiceHomeTargetKindSeriesList},
		{api.VoiceHomeEntryKeyAuthors, "作者", "位", 30, api.VoiceHomeTargetKindPicker},
		{api.VoiceHomeEntryKeyTags, "标签", "个", 60, api.VoiceHomeTargetKindPicker},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("入口条:\n got  %+v\n want %+v", got, want)
	}
	if q := home.Entries[0].Target.Query; q == nil || q.Order != nil || q.Rating != nil || q.Seed != nil {
		t.Fatalf("「全部」的条件应只有库 (顺序省略 = 随机), 实际 %+v", q)
	}
	if q := home.Entries[1].Target.Query; q == nil || q.Rating == nil || *q.Rating != api.VoiceRatingRangeStars4Up {
		t.Fatalf("「高分」的条件应是 4 星以上, 实际 %+v", q)
	}
	if home.Entries[2].Target.Query != nil || home.Entries[3].Target.Picker == nil || *home.Entries[3].Target.Picker != api.VoiceHomePickerAuthor ||
		*home.Entries[4].Target.Picker != api.VoiceHomePickerTag {
		t.Fatal("系列 / 作者 / 标签格的目标不对")
	}

	// 栏目 (名字取不到的标签栏目整条不出)
	var titles []string
	for _, s := range home.Shelves {
		titles = append(titles, s.Title)
	}
	if !slices.Equal(titles, []string{"没听过 · 30 分钟以内", "没听完的系列", "标签 · 纯爱", "作者 · 小烟"}) {
		t.Fatalf("栏目标题不对: %v", titles)
	}
	short := home.Shelves[0]
	if a := home.Shelves[3]; a.Kind != api.VoiceHomeShelfKindAuthor || a.All == nil || a.All.Query.Author == nil || *a.All.Query.Author != "小烟" {
		t.Fatalf("作者栏目的全部条件应是那一位: %+v", a.All)
	}
	if short.All == nil || short.All.Query == nil || short.All.Query.Durations == nil ||
		!slices.Equal(*short.All.Query.Durations, []api.VoiceDurationRange{api.VoiceDurationRangeShort, api.VoiceDurationRangeMedium}) ||
		short.All.Query.Seed == nil || *short.All.Query.Seed != "shelf-seed" || *short.All.Query.Order != api.VoiceQueryOrderRandom || short.Series == nil || short.Total != 190 {
		t.Fatalf("「没听过 · 30 分钟以内」的全部条件不对: %+v", short.All)
	}
	ser := home.Shelves[1]
	if ser.All != nil || ser.Items == nil || len(ser.Items) != 0 || len(ser.Series) != 1 {
		t.Fatalf("系列栏目应没有全部、items 为空数组: %+v", ser)
	}
	sp := ser.Series[0]
	if sp.Name != "舅妈" || sp.Author == nil || *sp.Author != "小烟" || sp.Studio != nil || sp.CompletedCount != 1 || sp.EpisodeCount != 2 ||
		sp.NextMediaId == nil || *sp.NextMediaId != 9 || len(sp.Episodes) != 2 || sp.Episodes[0].MyProgress == nil || sp.Episodes[1].MyProgress != nil {
		t.Fatalf("系列进度不对: %+v", sp)
	}
}

func TestVoiceHome_到上限不给nextBatch(t *testing.T) {
	f := homeLibFixture()
	f.Today.HasNext = false
	out, err := voiceHomeOf(api.VoiceTypeAudioDrama, f, map[int64]api.MediaCard{}, map[int64]string{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Today.NextBatch != nil || out.Today.Items == nil || len(out.Shelves) != 0 {
		t.Fatalf("到上限应省略 nextBatch; 卡片都取不到时各块为空数组、栏目不出: %+v", out)
	}
}

// 条件往返: library 给的条件翻成请求体, 再按 /browse/voice/query 的翻法翻回去, 应与原来一模一样 (iOS 原样回传就是这条路)。
func TestVoiceHome_条件往返不走样(t *testing.T) {
	seed := "s"
	targets := []*libraryv1.VoiceQueryTarget{
		{Filter: &libraryv1.VoiceFilter{VoiceType: "hanmai"}},
		{Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", TagIds: []int64{3, 5}, Author: "小烟", SeriesKind: libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_SINGLE,
			ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED, Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_FIVE,
			Duration: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_LONG, FavoritesOnly: true}, Order: libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC},
		{Filter: &libraryv1.VoiceFilter{VoiceType: "audio_drama", NoTags: true,
			Durations: []libraryv1.VoiceDurationRange{libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT, libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_MEDIUM}},
			Order: libraryv1.VoiceOrder_VOICE_ORDER_RANDOM, Seed: &seed},
	}
	for i, tg := range targets {
		in, err := voiceQueryInputOf(api.VoiceType(tg.GetFilter().GetVoiceType()), tg)
		if err != nil {
			t.Fatal(err)
		}
		back, err := voiceQueryRequestOf(&in)
		if err != nil {
			t.Fatalf("%d: 翻回去报错 %v", i, err)
		}
		if !proto.Equal(back.GetFilter(), tg.GetFilter()) || back.GetOrder() != tg.GetOrder() || back.GetSeed() != tg.GetSeed() || (back.Seed == nil) != (tg.Seed == nil) {
			t.Errorf("%d: 往返走样:\n 原 %v\n 回 %v", i, tg, back)
		}
	}
}

// 两边的枚举逐个对得上、每个都有叫法: library 加了值而网关没跟上, 这里先红 (而不是运行时吐 500)。
func TestVoiceHome_枚举对照与叫法齐全(t *testing.T) {
	for v, name := range libraryv1.VoiceTodayReason_name {
		k, ok := voiceTodayReasonFromProto[libraryv1.VoiceTodayReason(v)]
		if v != 0 && (!ok || !k.Valid() || voiceReasonLabel(k, 4) == "") {
			t.Errorf("理由 %s 没有对照或叫法", name)
		}
	}
	for v, name := range libraryv1.VoiceHomeEntryKey_name {
		k, ok := voiceHomeEntryKeyFromProto[libraryv1.VoiceHomeEntryKey(v)]
		if label, mw := voiceEntryNaming(api.VoiceTypeHanmai, k); v != 0 && (!ok || !k.Valid() || label == "" || mw == "") {
			t.Errorf("入口格 %s 没有对照、名字或量词", name)
		}
	}
	for v, name := range libraryv1.VoiceHomeTargetKind_name {
		if k, ok := voiceHomeTargetKindFromProto[libraryv1.VoiceHomeTargetKind(v)]; v != 0 && (!ok || !k.Valid()) {
			t.Errorf("目标 %s 没有对照", name)
		}
	}
	for v, name := range libraryv1.VoiceHomePicker_name {
		if k, ok := voiceHomePickerFromProto[libraryv1.VoiceHomePicker(v)]; v != 0 && (!ok || !k.Valid()) {
			t.Errorf("选择 %s 没有对照", name)
		}
	}
	for v, name := range libraryv1.VoiceHomeShelfKind_name {
		if k, ok := voiceHomeShelfKindFromProto[libraryv1.VoiceHomeShelfKind(v)]; v != 0 && (!ok || !k.Valid()) {
			t.Errorf("栏目 %s 没有对照", name)
		}
	}
	if len(voiceTodayReasonFromProto) != len(libraryv1.VoiceTodayReason_name)-1 || len(voiceHomeEntryKeyFromProto) != len(libraryv1.VoiceHomeEntryKey_name)-1 ||
		len(voiceHomeTargetKindFromProto) != len(libraryv1.VoiceHomeTargetKind_name)-1 || len(voiceHomePickerFromProto) != len(libraryv1.VoiceHomePicker_name)-1 ||
		len(voiceHomeShelfKindFromProto) != len(libraryv1.VoiceHomeShelfKind_name)-1 {
		t.Error("对照表与 proto 枚举的个数不一致")
	}
}

// 量词按库 (shared.VoiceMeasureWord): 喊麦的今天的一批与按集数的格是「首」, 系列 / 作者 / 标签格的量词不变; 音声是「集」。
func TestVoiceHome_量词按库(t *testing.T) {
	cards := map[int64]api.MediaCard{}
	for id := int64(1); id <= 20; id++ {
		cards[id] = api.MediaCard{MediaType: api.MediaTypeVoice, MediaId: id}
	}
	byCount := map[api.VoiceHomeEntryKey]bool{api.VoiceHomeEntryKeyAll: true, api.VoiceHomeEntryKeyUnplayed: true,
		api.VoiceHomeEntryKeyFavorites: true, api.VoiceHomeEntryKeyHighlyRated: true}
	dims := map[api.VoiceHomeEntryKey]string{api.VoiceHomeEntryKeySeries: "个", api.VoiceHomeEntryKeyAuthors: "位", api.VoiceHomeEntryKeyTags: "个"}
	for vt, mw := range map[api.VoiceType]string{api.VoiceTypeHanmai: "首", api.VoiceTypeAudioDrama: "集"} {
		home, err := voiceHomeOf(vt, homeLibFixture(), cards, map[int64]string{5: "纯爱"})
		if err != nil {
			t.Fatal(err)
		}
		if home.Today.MeasureWord != mw {
			t.Errorf("%s: 今天的一批的量词应 %q, 实际 %q", vt, mw, home.Today.MeasureWord)
		}
		for _, e := range home.Entries {
			want := dims[e.Key]
			if byCount[e.Key] {
				want = mw
			}
			if e.MeasureWord != want {
				t.Errorf("%s: %s 格的量词应 %q, 实际 %q", vt, e.Key, want, e.MeasureWord)
			}
		}
	}
}
