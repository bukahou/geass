package browse

import (
	"context"
	"reflect"
	"testing"

	"connectrpc.com/connect"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// fakeVoiceStudio 记下送到下游的请求, 回固定的数据。
type fakeVoiceStudio struct {
	voicev1connect.VoiceServiceClient
	order    *voicev1.ListByOrderRequest
	series   *voicev1.ListSeriesRequest
	bySeries *voicev1.ListBySeriesRequest
	calls    int
}

func (f *fakeVoiceStudio) ListByOrder(_ context.Context, r *connect.Request[voicev1.ListByOrderRequest]) (*connect.Response[voicev1.ListByOrderResponse], error) {
	f.calls++
	f.order = r.Msg
	return connect.NewResponse(&voicev1.ListByOrderResponse{Page: &voicev1.Page{Items: []*voicev1.Voice{{Id: 1, Title: "a", Studio: "步非烟", Season: 2}}}}), nil
}

func (f *fakeVoiceStudio) ListSeries(_ context.Context, r *connect.Request[voicev1.ListSeriesRequest]) (*connect.Response[voicev1.ListSeriesResponse], error) {
	f.calls++
	f.series = r.Msg
	a := &voicev1.SeriesSummary{Series: "舅妈的诱惑", Studio: "步非烟", Season: 2, EpisodeCount: 4, FirstEpisodeId: 34, VoiceType: "audio_drama"}
	q := &voicev1.SeriesSummary{Series: "性感妈妈", EpisodeCount: 12, FirstEpisodeId: 93, VoiceType: "hanmai"}
	return connect.NewResponse(&voicev1.ListSeriesResponse{
		Items: []*voicev1.SeriesSummary{q, a},
		Groups: []*voicev1.SeriesGroup{
			{Studio: "步非烟", Season: 2, Items: []*voicev1.SeriesSummary{a}},
			{Items: []*voicev1.SeriesSummary{q}},
		},
	}), nil
}

func (f *fakeVoiceStudio) ListStudios(context.Context, *connect.Request[voicev1.ListStudiosRequest]) (*connect.Response[voicev1.ListStudiosResponse], error) {
	f.calls++
	return connect.NewResponse(&voicev1.ListStudiosResponse{
		Items: []*voicev1.StudioStat{{Studio: "步非烟", WorkCount: 78, SeriesCount: 13, Seasons: []*voicev1.SeasonStat{
			{Season: 2, WorkCount: 46, SeriesCount: 6, WorkCounts: []*voicev1.VoiceTypeCount{{VoiceType: "audio_drama", Count: 45}, {VoiceType: "hanmai", Count: 1}}},
			{Season: 3, WorkCount: 21, SeriesCount: 4, WorkCounts: []*voicev1.VoiceTypeCount{{VoiceType: "audio_drama", Count: 21}}}},
			WorkCounts: []*voicev1.VoiceTypeCount{{VoiceType: "audio_drama", Count: 76}, {VoiceType: "hanmai", Count: 2}}}},
		NoStudioWorkCount: 32, NoStudioSeriesCount: 2,
		NoStudioWorkCounts: []*voicev1.VoiceTypeCount{{VoiceType: "hanmai", Count: 30}, {VoiceType: "audio_drama", Count: 2}},
	}), nil
}

func (f *fakeVoiceStudio) GetByID(context.Context, *connect.Request[voicev1.GetByIDRequest]) (*connect.Response[voicev1.GetByIDResponse], error) {
	return connect.NewResponse(&voicev1.GetByIDResponse{Detail: &voicev1.VoiceDetail{Voice: &voicev1.Voice{Id: 60, Series: "教师妈妈"}}}), nil
}

func (f *fakeVoiceStudio) ListBySeries(_ context.Context, r *connect.Request[voicev1.ListBySeriesRequest]) (*connect.Response[voicev1.ListBySeriesResponse], error) {
	f.bySeries = r.Msg
	return connect.NewResponse(&voicev1.ListBySeriesResponse{Page: &voicev1.Page{}}), nil
}

func (f *fakeVoiceStudio) ListByTags(context.Context, *connect.Request[voicev1.ListByTagsRequest]) (*connect.Response[voicev1.ListByTagsResponse], error) {
	return connect.NewResponse(&voicev1.ListByTagsResponse{Page: &voicev1.Page{}}), nil
}

// 全部音声 / 系列清单: 出品方 / 季 / 没有出品方三个参数原样送到下游; 不传 = 零值 (与加参数之前等价)。
func Test音声_出品方与季筛选送到下游(t *testing.T) {
	studio, season, no := "步非烟", 2, true
	v := &fakeVoiceStudio{}
	h := &Handler{media: &client.MediaClients{Voice: v}}
	resp, err := h.ListVoice(adultCtx(), api.ListVoiceRequestObject{Params: api.ListVoiceParams{Studio: &studio, SeasonNo: &season}})
	if err != nil {
		t.Fatal(err)
	}
	if v.order.GetStudio() != "步非烟" || v.order.GetSeason() != 2 || v.order.GetNoStudio() {
		t.Fatalf("ListByOrder 应带 studio=步非烟 season=2, 实际 %+v", v.order)
	}
	card := resp.(api.ListVoice200JSONResponse).Items[0]
	if card.Maker == nil || *card.Maker != "步非烟" || card.SeasonNo == nil || *card.SeasonNo != 2 {
		t.Fatalf("卡片应带出品方 (maker) 与季号, 实际 maker=%v seasonNo=%v", card.Maker, card.SeasonNo)
	}
	if _, err := h.ListVoiceSeries(adultCtx(), api.ListVoiceSeriesRequestObject{Params: api.ListVoiceSeriesParams{NoStudio: &no}}); err != nil {
		t.Fatal(err)
	}
	if !v.series.GetNoStudio() || v.series.GetStudio() != "" || v.series.GetSeason() != 0 {
		t.Fatalf("ListSeries 应只带 no_studio, 实际 %+v", v.series)
	}
	if _, err := h.ListVoice(adultCtx(), api.ListVoiceRequestObject{}); err != nil || v.order.GetStudio() != "" || v.order.GetSeason() != 0 || v.order.GetNoStudio() {
		t.Fatalf("不传参数应全为零值, 实际 %+v err=%v", v.order, err)
	}
}

// seasonNo < 1 → 400 且不打下游 (契约 minimum: 1 的执行者)。
func Test音声_季号小于1报400(t *testing.T) {
	zero := 0
	v := &fakeVoiceStudio{}
	h := &Handler{media: &client.MediaClients{Voice: v}}
	if _, err := h.ListVoice(adultCtx(), api.ListVoiceRequestObject{Params: api.ListVoiceParams{SeasonNo: &zero}}); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("ListVoice seasonNo=0 应 400, 实际 %v", err)
	}
	if _, err := h.ListVoiceSeries(adultCtx(), api.ListVoiceSeriesRequestObject{Params: api.ListVoiceSeriesParams{SeasonNo: &zero}}); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("ListVoiceSeries seasonNo=0 应 400, 实际 %v", err)
	}
	if v.calls != 0 {
		t.Fatalf("参数不合法时不该打下游, 实际 %d 次", v.calls)
	}
}

// 系列清单: items 保持原形态与顺序; groups 照下游的分组与顺序给, 没有出品方 / 季的组省略这两个字段。
func Test音声系列清单_分组照下游给(t *testing.T) {
	v := &fakeVoiceStudio{}
	resp, err := (&Handler{media: &client.MediaClients{Voice: v}}).ListVoiceSeries(adultCtx(), api.ListVoiceSeriesRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	out := resp.(api.ListVoiceSeries200JSONResponse)
	if len(out.Items) != 2 || out.Items[0].Series != "性感妈妈" || out.Items[1].Series != "舅妈的诱惑" {
		t.Fatalf("items 顺序应照下游, 实际 %+v", out.Items)
	}
	if out.Items[0].Studio != nil || out.Items[0].SeasonNo != nil || out.Items[1].Studio == nil || *out.Items[1].Studio != "步非烟" || *out.Items[1].SeasonNo != 2 {
		t.Fatalf("没有出品方 / 季的系列省略这两个字段, 有的照给, 实际 %+v", out.Items)
	}
	// groups 在契约上可选 (兼容旧服务端), 但本服务端总是给
	if out.Groups == nil || len(*out.Groups) != 2 {
		t.Fatalf("应有两组, 实际 %+v", out.Groups)
	}
	g0, g1 := (*out.Groups)[0], (*out.Groups)[1]
	if g0.Studio == nil || *g0.Studio != "步非烟" || g0.SeasonNo == nil || *g0.SeasonNo != 2 || len(g0.Items) != 1 || g0.Items[0].FirstEpisodeId != 34 {
		t.Fatalf("第一组应是 步非烟 · 2, 实际 %+v", g0)
	}
	if g1.Studio != nil || g1.SeasonNo != nil || len(g1.Items) != 1 || g1.Items[0].FirstEpisodeId != 93 {
		t.Fatalf("没有出品方的组应省略 studio / seasonNo, 实际 %+v", g1)
	}
}

// 出品方清单: 门禁在取数之前; 计数与顺序照下游给。
func Test音声出品方清单_门禁与计数(t *testing.T) {
	if _, err := (&Handler{}).ListVoiceStudios(shared.WithPermissionSet(context.Background()), api.ListVoiceStudiosRequestObject{}); code(t, err) != connect.CodePermissionDenied {
		t.Fatalf("无权者应 403, 实际 %v", err)
	}
	resp, err := (&Handler{media: &client.MediaClients{Voice: &fakeVoiceStudio{}}}).ListVoiceStudios(adultCtx(), api.ListVoiceStudiosRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	out := resp.(api.ListVoiceStudios200JSONResponse)
	if len(out.Items) != 1 || out.Items[0].Studio != "步非烟" || out.Items[0].WorkCount != 78 || out.Items[0].SeriesCount != 13 {
		t.Fatalf("出品方应照下游给, 实际 %+v", out.Items)
	}
	if s := out.Items[0].Seasons; len(s) != 2 || s[0].SeasonNo != 2 || s[0].WorkCount != 46 || s[0].SeriesCount != 6 || s[1].SeasonNo != 3 {
		t.Fatalf("季应照下游给, 实际 %+v", s)
	}
	if out.NoStudio.WorkCount != 32 || out.NoStudio.SeriesCount != 2 {
		t.Fatalf("没有出品方的计数应为 32 / 2, 实际 %+v", out.NoStudio)
	}
	// 各级按库拆开的段: 音声在前喊麦在后 (与下游的顺序无关), 每段配这一库的量词
	ad, hm := api.VoiceTypeAudioDrama, api.VoiceTypeHanmai
	for _, c := range []struct {
		name string
		got  []api.VoiceCountPart
		want []api.VoiceCountPart
	}{
		{"出品方", out.Items[0].WorkCountParts, []api.VoiceCountPart{{VoiceType: ad, Count: 76, MeasureWord: "集"}, {VoiceType: hm, Count: 2, MeasureWord: "首"}}},
		{"第 2 季", out.Items[0].Seasons[0].WorkCountParts, []api.VoiceCountPart{{VoiceType: ad, Count: 45, MeasureWord: "集"}, {VoiceType: hm, Count: 1, MeasureWord: "首"}}},
		{"第 3 季 (单库)", out.Items[0].Seasons[1].WorkCountParts, []api.VoiceCountPart{{VoiceType: ad, Count: 21, MeasureWord: "集"}}},
		{"没有出品方", out.NoStudio.WorkCountParts, []api.VoiceCountPart{{VoiceType: ad, Count: 2, MeasureWord: "集"}, {VoiceType: hm, Count: 30, MeasureWord: "首"}}},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s 的计数段应 %+v, 实际 %+v", c.name, c.want, c.got)
		}
	}
}

// related 不出「同一系列」(同系列各集由详情的 volumes 给), 也就不该去查同系列;
// by-facet 的 series 维度照旧只按名字、不带出品方 (给旧客户端) —— 同时是 fake 确实记得到调用的对照。
func Test音声相关_不出同一系列而byfacet照旧(t *testing.T) {
	v := &fakeVoiceStudio{}
	h := &Handler{media: &client.MediaClients{Voice: v}}
	resp, err := h.GetVoiceRelated(adultCtx(), api.GetVoiceRelatedRequestObject{Id: 60})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range resp.(api.GetVoiceRelated200JSONResponse).Groups {
		if g.Key == "sameSeries" {
			t.Fatalf("related 不该再有 sameSeries 组, 实际 %+v", g)
		}
	}
	if v.bySeries != nil {
		t.Fatalf("related 不该再查同一系列, 实际查了 %+v", v.bySeries)
	}
	req := facetReq(api.MediaTypeVoice, api.FacetFieldSeries)
	req.Params.Value = "教师妈妈"
	if _, err := h.BrowseByFacet(adultCtx(), req); err != nil {
		t.Fatal(err)
	}
	if v.bySeries == nil || v.bySeries.Studio != nil {
		t.Fatalf("by-facet 的 series 维度不应带出品方, 实际 %+v", v.bySeries)
	}
}

// 系列清单的量词按系列的类型 (下游给, 看第一集): 音声「集」、喊麦「首」; 平铺与分组两处一致。
// 不带 voiceType 的请求里两个库的系列混在一起, 量词只能逐项给。
func Test音声系列清单_量词按系列的类型(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Voice: &fakeVoiceStudio{}}}
	resp, err := h.ListVoiceSeries(adultCtx(), api.ListVoiceSeriesRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	out := resp.(api.ListVoiceSeries200JSONResponse)
	want := map[string]string{"性感妈妈": "首", "舅妈的诱惑": "集"}
	if len(out.Items) != len(want) {
		t.Fatalf("应 %d 个系列, 实际 %+v", len(want), out.Items)
	}
	for _, it := range out.Items {
		if it.MeasureWord != want[it.Series] {
			t.Errorf("平铺 %s 的量词应是 %q, 实际 %q", it.Series, want[it.Series], it.MeasureWord)
		}
	}
	for _, g := range *out.Groups {
		for _, it := range g.Items {
			if it.MeasureWord != want[it.Series] {
				t.Errorf("分组 %s 的量词应是 %q, 实际 %q", it.Series, want[it.Series], it.MeasureWord)
			}
		}
	}
}
