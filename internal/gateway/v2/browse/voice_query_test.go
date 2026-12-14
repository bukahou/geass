package browse

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	"github.com/bukahou/geass/gen/media/tag/v1/tagv1connect"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// fakeVoiceLib 记下送到 library 的请求, 回固定的结果; calls 数被调了几次 (门禁 / 参数错误时应为 0)。
type fakeVoiceLib struct {
	libraryv1connect.LibraryServiceClient
	calls int
	req   *libraryv1.QueryVoicesRequest
	resp  *libraryv1.QueryVoicesResponse
	opts  *libraryv1.GetVoiceFilterOptionsResponse
	optVT string
}

func (f *fakeVoiceLib) QueryVoices(_ context.Context, r *connect.Request[libraryv1.QueryVoicesRequest]) (*connect.Response[libraryv1.QueryVoicesResponse], error) {
	f.calls++
	f.req = r.Msg
	return connect.NewResponse(f.resp), nil
}

func (f *fakeVoiceLib) GetVoiceFilterOptions(_ context.Context, r *connect.Request[libraryv1.GetVoiceFilterOptionsRequest]) (*connect.Response[libraryv1.GetVoiceFilterOptionsResponse], error) {
	f.calls++
	f.optVT = r.Msg.GetVoiceType()
	return connect.NewResponse(f.opts), nil
}

// fakeVoiceCards 按 id 给卡片 (没有 404 的那一集模拟两次读之间被删掉)。
type fakeVoiceCards struct {
	voicev1connect.VoiceServiceClient
	missing int64
}

func (f fakeVoiceCards) ListByIDs(_ context.Context, r *connect.Request[voicev1.ListByIDsRequest]) (*connect.Response[voicev1.ListByIDsResponse], error) {
	var out []*voicev1.Voice
	for _, id := range r.Msg.GetIds() {
		if id != f.missing {
			out = append(out, &voicev1.Voice{Id: id, Title: "t", VoiceType: "audio_drama"})
		}
	}
	// 顺序打乱: 拼行要按 library 的顺序, ⛔ 不按 media 回来的顺序
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return connect.NewResponse(&voicev1.ListByIDsResponse{Items: out}), nil
}

func TestVoiceQuery_门禁在一切之前(t *testing.T) {
	lib := &fakeVoiceLib{}
	h := &Handler{lib: lib}
	body := &api.VoiceQueryInput{VoiceType: api.VoiceTypeAudioDrama}
	if _, err := h.QueryVoice(context.Background(), api.QueryVoiceRequestObject{Body: body}); code(t, err) != connect.CodeUnauthenticated {
		t.Fatalf("访客应 401, 实际 %v", err)
	}
	noPerm := shared.WithPermissionSet(context.Background())
	if _, err := h.QueryVoice(noPerm, api.QueryVoiceRequestObject{Body: body}); code(t, err) != connect.CodePermissionDenied {
		t.Fatalf("无 content:adult 应 403, 实际 %v", err)
	}
	params := api.GetVoiceFilterOptionsParams{VoiceType: api.VoiceTypeAudioDrama}
	if _, err := h.GetVoiceFilterOptions(context.Background(), api.GetVoiceFilterOptionsRequestObject{Params: params}); code(t, err) != connect.CodeUnauthenticated {
		t.Fatalf("筛选项: 访客应 401, 实际 %v", err)
	}
	if _, err := h.GetVoiceFilterOptions(noPerm, api.GetVoiceFilterOptionsRequestObject{Params: params}); code(t, err) != connect.CodePermissionDenied {
		t.Fatalf("筛选项: 无权限应 403, 实际 %v", err)
	}
	if lib.calls != 0 {
		t.Fatalf("门禁挡住时不该调 library, 实际 %d 次", lib.calls)
	}
}

func TestVoiceQuery_契约层面的取值不合法直接400(t *testing.T) {
	lib := &fakeVoiceLib{}
	h := &Handler{lib: lib}
	cases := map[string]*api.VoiceQueryInput{
		"库不认识":    {VoiceType: "nope"},
		"库没给":     {},
		"顺序不认识":   {VoiceType: api.VoiceTypeAudioDrama, Order: ptr(api.VoiceQueryOrder("hot"))},
		"系列不认识":   {VoiceType: api.VoiceTypeAudioDrama, SeriesKind: ptr(api.VoiceSeriesKind("x"))},
		"状态不认识":   {VoiceType: api.VoiceTypeAudioDrama, ListenStatus: ptr(api.VoiceListenStatus("x"))},
		"评分档不认识":  {VoiceType: api.VoiceTypeAudioDrama, Rating: ptr(api.VoiceRatingRange("x"))},
		"时长档不认识":  {VoiceType: api.VoiceTypeAudioDrama, Duration: ptr(api.VoiceDurationRange("x"))},
		"作者空白":    {VoiceType: api.VoiceTypeAudioDrama, Author: ptr("  ")},
		"limit 0": {VoiceType: api.VoiceTypeAudioDrama, Limit: ptr(0)},
	}
	for name, body := range cases {
		if _, err := h.QueryVoice(adultCtx(), api.QueryVoiceRequestObject{Body: body}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}
	if _, err := h.QueryVoice(adultCtx(), api.QueryVoiceRequestObject{}); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("没有请求体应 400, 实际 %v", err)
	}
	if _, err := h.GetVoiceFilterOptions(adultCtx(), api.GetVoiceFilterOptionsRequestObject{Params: api.GetVoiceFilterOptionsParams{VoiceType: "nope"}}); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("筛选项: 库不认识应 400, 实际 %v", err)
	}
	if lib.calls != 0 {
		t.Fatalf("参数不合法时不该调 library, 实际 %d 次", lib.calls)
	}
}

func TestVoiceQuery_原样转发并按library的顺序拼行(t *testing.T) {
	rem := int32(30)
	lib := &fakeVoiceLib{resp: &libraryv1.QueryVoicesResponse{
		Items: []*libraryv1.VoiceItem{
			{MediaId: 3, MyRating: 4, Favorited: true, Progress: &historyv1.EpisodeProgress{IsCompleted: true, WatchDuration: 900, ProgressPercent: 97, RemainingSeconds: &rem}},
			{MediaId: 7},
			{MediaId: 5},
		},
		Total: 9, NextCursor: "c2", Seed: "s1", Order: libraryv1.VoiceOrder_VOICE_ORDER_RANDOM,
	}}
	h := &Handler{lib: lib, media: &client.MediaClients{Voice: fakeVoiceCards{missing: 7}}}
	body := &api.VoiceQueryInput{
		VoiceType: api.VoiceTypeHanmai, TagIds: &[]int64{3, 1}, NoTags: ptr(false), Author: ptr("小烟"),
		SeriesKind: ptr(api.VoiceSeriesKindSingle), ListenStatus: ptr(api.VoiceListenStatusInProgress),
		Rating: ptr(api.VoiceRatingRangeStars4Up), Duration: ptr(api.VoiceDurationRangeVeryLong), FavoritesOnly: ptr(true),
		Order: ptr(api.VoiceQueryOrderRandom), Seed: ptr("s1"), Cursor: ptr("c1"), Limit: ptr(30),
	}
	resp, err := h.QueryVoice(adultCtx(), api.QueryVoiceRequestObject{Body: body})
	if err != nil {
		t.Fatal(err)
	}
	f := lib.req.GetFilter()
	if f.GetVoiceType() != "hanmai" || len(f.GetTagIds()) != 2 || f.GetAuthor() != "小烟" || f.GetNoTags() ||
		f.GetSeriesKind() != libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_SINGLE ||
		f.GetListenStatus() != libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_IN_PROGRESS ||
		f.GetRating() != libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_FOUR ||
		f.GetDuration() != libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_VERY_LONG || !f.GetFavoritesOnly() {
		t.Fatalf("条件翻译不对: %+v", f)
	}
	if lib.req.GetOrder() != libraryv1.VoiceOrder_VOICE_ORDER_RANDOM || lib.req.GetSeed() != "s1" || lib.req.GetCursor() != "c1" || lib.req.GetLimit() != 30 {
		t.Fatalf("顺序 / 种子 / 游标 / limit 应原样转发, 实际 %+v", lib.req)
	}
	page := resp.(api.QueryVoice200JSONResponse)
	if len(page.Items) != 2 || page.Items[0].Card.MediaId != 3 || page.Items[1].Card.MediaId != 5 {
		t.Fatalf("应按 library 的顺序拼行、跳过取不到卡片的 7, 实际 %+v", page.Items)
	}
	first, second := page.Items[0], page.Items[1]
	if !first.IsFavorited || first.MyRating == nil || *first.MyRating != 4 || first.MyProgress == nil ||
		!first.MyProgress.IsCompleted || first.MyProgress.WatchedSeconds != 900 || first.MyProgress.RemainingSeconds == nil {
		t.Fatalf("第一行的我的状态不对: %+v", first)
	}
	if second.IsFavorited || second.MyRating != nil || second.MyProgress != nil {
		t.Fatalf("没有记录的一行不该带进度 / 评分: %+v", second)
	}
	if page.Total != 9 || page.Order != api.VoiceQueryOrderRandom || page.Seed == nil || *page.Seed != "s1" || page.NextCursor == nil || *page.NextCursor != "c2" {
		t.Fatalf("total / order / seed / nextCursor 应原样: %+v", page)
	}

	// 什么都不给: 下游拿到零值 (默认顺序、没有种子、limit 0 = 默认); 非随机且没有下一页时省略 seed 与 nextCursor
	lib.resp = &libraryv1.QueryVoicesResponse{Order: libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC}
	resp, err = h.QueryVoice(adultCtx(), api.QueryVoiceRequestObject{Body: &api.VoiceQueryInput{VoiceType: api.VoiceTypeAudioDrama}})
	if err != nil {
		t.Fatal(err)
	}
	if lib.req.GetOrder() != libraryv1.VoiceOrder_VOICE_ORDER_UNSPECIFIED || lib.req.Seed != nil || lib.req.GetLimit() != 0 || lib.req.GetFilter().GetAuthor() != "" {
		t.Fatalf("不给时应全是零值, 实际 %+v", lib.req)
	}
	page = resp.(api.QueryVoice200JSONResponse)
	if page.Seed != nil || page.NextCursor != nil || page.Items == nil || page.Order != api.VoiceQueryOrderAddedDesc {
		t.Fatalf("应省略 seed / nextCursor、items 为空数组, 实际 %+v", page)
	}
}

type fakeVoiceTagNames struct {
	tagv1connect.TagServiceClient
	tagErr error
}

func (f fakeVoiceTagNames) ListByIDs(context.Context, *connect.Request[tagv1.ListByIDsRequest]) (*connect.Response[tagv1.ListByIDsResponse], error) {
	if f.tagErr != nil {
		return nil, f.tagErr
	}
	return connect.NewResponse(&tagv1.ListByIDsResponse{Items: []*tagv1.Tag{{Id: 5, Name: "纯爱"}}}), nil
}

func voiceOptionsFixture() *libraryv1.GetVoiceFilterOptionsResponse {
	return &libraryv1.GetVoiceFilterOptionsResponse{
		Total: 12, Orders: []libraryv1.VoiceOrder{libraryv1.VoiceOrder_VOICE_ORDER_RANDOM, libraryv1.VoiceOrder_VOICE_ORDER_LAST_PLAYED_DESC},
		Tags:           []*libraryv1.VoiceTagCount{{TagId: 5, Count: 3}, {TagId: 6, Count: 0}},
		UntaggedCount:  2,
		Authors:        []*libraryv1.VoiceAuthorCount{{Name: "小烟", Count: 4}},
		SeriesKinds:    []*libraryv1.VoiceSeriesKindCount{{Kind: libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_IN_SERIES, Count: 5}},
		ListenStatuses: []*libraryv1.VoiceListenStatusCount{{Status: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_COMPLETED, Count: 1}},
		Ratings:        []*libraryv1.VoiceRatingRangeCount{{Range: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_UNRATED, Count: 7}},
		Durations: []*libraryv1.VoiceDurationRangeOption{
			{Range: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT, MinSeconds: 0, MaxSeconds: 900, Count: 1},
			{Range: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_MEDIUM, MinSeconds: 900, MaxSeconds: 1800, Count: 2},
			{Range: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_LONG, MinSeconds: 1800, MaxSeconds: 3600, Count: 3},
			{Range: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_VERY_LONG, MinSeconds: 3600, Count: 4},
		},
		FavoriteCount: 8,
	}
}

func TestVoiceFilterOptions_叫法与形状(t *testing.T) {
	lib := &fakeVoiceLib{opts: voiceOptionsFixture()}
	h := &Handler{lib: lib, media: &client.MediaClients{Tag: fakeVoiceTagNames{}}}
	resp, err := h.GetVoiceFilterOptions(adultCtx(), api.GetVoiceFilterOptionsRequestObject{Params: api.GetVoiceFilterOptionsParams{VoiceType: api.VoiceTypeHanmai}})
	if err != nil {
		t.Fatal(err)
	}
	if lib.optVT != "hanmai" {
		t.Fatalf("库应原样转发, 实际 %q", lib.optVT)
	}
	o := resp.(api.GetVoiceFilterOptions200JSONResponse)
	if o.VoiceType != api.VoiceTypeHanmai || o.Total != 12 || o.CountMeasureWord != "首" {
		t.Fatalf("头部不对: %+v", o)
	}
	if len(o.Orders) != 2 || o.Orders[0].Key != api.VoiceQueryOrderRandom || o.Orders[0].Label != "随机" || o.Orders[1].Label != "最近听过" {
		t.Fatalf("顺序与叫法不对 (第一个是默认): %+v", o.Orders)
	}
	if o.Tags.Label != "标签" || o.Tags.MeasureWord != "个" || o.Tags.Untagged.Label != "没有标签" || o.Tags.Untagged.Count != 2 ||
		len(o.Tags.Items) != 2 || o.Tags.Items[0].Name != "纯爱" || o.Tags.Items[1].Name != "" || o.Tags.Items[1].Count != 0 {
		t.Fatalf("标签不对 (取不到名字的给空串): %+v", o.Tags)
	}
	if o.Authors.Label != "作者" || o.Authors.MeasureWord != "位" || len(o.Authors.Items) != 1 || o.Authors.Items[0].Count != 4 {
		t.Fatalf("作者不对: %+v", o.Authors)
	}
	if o.SeriesKinds.Label != "系列" || o.SeriesKinds.Items[0].Label != "系列里的" || o.ListenStatuses.Items[0].Label != "听完" ||
		o.Ratings.Items[0].Label != "没打分" || o.Favorites.OptionLabel != "只看收藏" || o.Favorites.Count != 8 {
		t.Fatalf("固定项的叫法不对: %+v / %+v / %+v / %+v", o.SeriesKinds, o.ListenStatuses, o.Ratings, o.Favorites)
	}
	wantDur := []string{"15 分钟以内", "15–30 分钟", "30–60 分钟", "1 小时以上"}
	for i, d := range o.Durations.Items {
		if d.Label != wantDur[i] {
			t.Errorf("时长档 %d 的叫法应 %q, 实际 %q", i, wantDur[i], d.Label)
		}
	}
	if last := o.Durations.Items[3]; last.MaxSeconds != nil || last.MinSeconds != 3600 {
		t.Errorf("最长那一档应省略 maxSeconds: %+v", last)
	}
	if first := o.Durations.Items[0]; first.MaxSeconds == nil || *first.MaxSeconds != 900 || first.MinSeconds != 0 {
		t.Errorf("最短那一档的边界不对: %+v", first)
	}

	h.media.Tag = fakeVoiceTagNames{tagErr: errors.New("tag 挂了")}
	if _, err := h.GetVoiceFilterOptions(adultCtx(), api.GetVoiceFilterOptionsRequestObject{Params: api.GetVoiceFilterOptionsParams{VoiceType: api.VoiceTypeHanmai}}); err == nil {
		t.Fatal("标签名取不到应整个报错 (⛔ 不给一排没有名字的标签)")
	}
}

// 两边的枚举逐个对得上、每个都有叫法: library 加了值而网关没跟上, 这里先红 (而不是运行时吐 500)。
func TestVoiceQuery_枚举对照与叫法齐全(t *testing.T) {
	for v, name := range libraryv1.VoiceOrder_name {
		if v == 0 {
			continue
		}
		k, ok := voiceOrderFromProto[libraryv1.VoiceOrder(v)]
		if !ok || voiceQueryOrderLabels[k] == "" || !k.Valid() {
			t.Errorf("顺序 %s 没有对照或叫法", name)
		}
	}
	for v, name := range libraryv1.VoiceSeriesKind_name {
		if k, ok := voiceSeriesKindFromProto[libraryv1.VoiceSeriesKind(v)]; v != 0 && (!ok || voiceSeriesKindLabels[k] == "" || !k.Valid()) {
			t.Errorf("系列 %s 没有对照或叫法", name)
		}
	}
	for v, name := range libraryv1.VoiceListenStatus_name {
		if k, ok := voiceListenStatusFromProto[libraryv1.VoiceListenStatus(v)]; v != 0 && (!ok || voiceListenStatusLabels[k] == "" || !k.Valid()) {
			t.Errorf("状态 %s 没有对照或叫法", name)
		}
	}
	for v, name := range libraryv1.VoiceRatingRange_name {
		if k, ok := voiceRatingRangeFromProto[libraryv1.VoiceRatingRange(v)]; v != 0 && (!ok || voiceRatingRangeLabels[k] == "" || !k.Valid()) {
			t.Errorf("评分档 %s 没有对照或叫法", name)
		}
	}
	for v, name := range libraryv1.VoiceDurationRange_name {
		if k, ok := voiceDurationRangeFromProto[libraryv1.VoiceDurationRange(v)]; v != 0 && (!ok || !k.Valid()) {
			t.Errorf("时长档 %s 没有对照", name)
		}
	}
	// 反向: 契约里的每个值都翻得过去 (表与契约的枚举个数一致)
	if len(voiceOrderToProto) != len(libraryv1.VoiceOrder_name)-1 || len(voiceSeriesKindToProto) != len(libraryv1.VoiceSeriesKind_name)-1 ||
		len(voiceListenStatusToProto) != len(libraryv1.VoiceListenStatus_name)-1 || len(voiceRatingRangeToProto) != len(libraryv1.VoiceRatingRange_name)-1 ||
		len(voiceDurationRangeToProto) != len(libraryv1.VoiceDurationRange_name)-1 {
		t.Error("对照表与 proto 枚举的个数不一致")
	}
}
