package browse

import (
	"context"
	"reflect"
	"testing"

	"connectrpc.com/connect"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// fakeVoiceFilter 记下送到下游的请求。
type fakeVoiceFilter struct {
	voicev1connect.VoiceServiceClient
	order  *voicev1.ListByOrderRequest
	series *voicev1.ListSeriesRequest
	facet  *voicev1.ListFacetStatsRequest
	calls  int
}

func (f *fakeVoiceFilter) ListByOrder(_ context.Context, r *connect.Request[voicev1.ListByOrderRequest]) (*connect.Response[voicev1.ListByOrderResponse], error) {
	f.calls++
	f.order = r.Msg
	return connect.NewResponse(&voicev1.ListByOrderResponse{Page: &voicev1.Page{}}), nil
}

func (f *fakeVoiceFilter) ListSeries(_ context.Context, r *connect.Request[voicev1.ListSeriesRequest]) (*connect.Response[voicev1.ListSeriesResponse], error) {
	f.calls++
	f.series = r.Msg
	return connect.NewResponse(&voicev1.ListSeriesResponse{}), nil
}

func (f *fakeVoiceFilter) ListFacetStats(_ context.Context, r *connect.Request[voicev1.ListFacetStatsRequest]) (*connect.Response[voicev1.ListFacetStatsResponse], error) {
	f.calls++
	f.facet = r.Msg
	return connect.NewResponse(&voicev1.ListFacetStatsResponse{Items: []*facetv1.FacetStat{{Value: "千媚", Count: 18}}}), nil
}

// fakeAvFacet 任何调用都记一次 (voiceType 用在别的类型上时不该打到下游)。
type fakeAvFacet struct {
	avv1connect.AVServiceClient
	calls int
}

func (f *fakeAvFacet) ListFacetStats(context.Context, *connect.Request[avv1.ListFacetStatsRequest]) (*connect.Response[avv1.ListFacetStatsResponse], error) {
	f.calls++
	return connect.NewResponse(&avv1.ListFacetStatsResponse{}), nil
}

// 全部音声: author 原样、tag 按 by-facet 同一规则解析 (逗号分隔、去重) 后送到下游; 与其它筛选一起带上。
func Test音声列表_作者与题材送到下游(t *testing.T) {
	v := &fakeVoiceFilter{}
	h := &Handler{media: &client.MediaClients{Voice: v}}
	author, tag, vt, singles := "千媚", "7, 8,7", api.ListVoiceParamsVoiceTypeHanmai, true
	if _, err := h.ListVoice(adultCtx(), api.ListVoiceRequestObject{Params: api.ListVoiceParams{
		Author: &author, Tag: &tag, VoiceType: &vt, SinglesOnly: &singles}}); err != nil {
		t.Fatal(err)
	}
	if v.order.GetAuthorName() != "千媚" || !reflect.DeepEqual(v.order.GetTagIds(), []int64{7, 8}) ||
		v.order.GetVoiceType() != "hanmai" || !v.order.GetSinglesOnly() {
		t.Fatalf("下游应收到 作者=千媚 题材=[7 8] 类型=hanmai 单篇, 实际 %+v", v.order)
	}
	// 不传 = 零值 (与加参数之前等价)
	if _, err := h.ListVoice(adultCtx(), api.ListVoiceRequestObject{}); err != nil || v.order.GetAuthorName() != "" || len(v.order.GetTagIds()) != 0 {
		t.Fatalf("不传应全为零值, 实际 %+v err=%v", v.order, err)
	}
}

// 题材不是数字 / 作者是空串 → 400 且不打下游。
func Test音声列表_作者空串或题材非法报400(t *testing.T) {
	empty, blank, bad := "", "  ", "7,x"
	v := &fakeVoiceFilter{}
	h := &Handler{media: &client.MediaClients{Voice: v}}
	for name, p := range map[string]api.ListVoiceParams{
		"作者空串": {Author: &empty}, "作者空白": {Author: &blank}, "题材非法": {Tag: &bad},
	} {
		if _, err := h.ListVoice(adultCtx(), api.ListVoiceRequestObject{Params: p}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}
	if _, err := h.ListVoiceSeries(adultCtx(), api.ListVoiceSeriesRequestObject{Params: api.ListVoiceSeriesParams{Author: &empty}}); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("系列清单作者空串应 400, 实际 %v", err)
	}
	if v.calls != 0 {
		t.Fatalf("参数不合法时不该打下游, 实际 %d 次", v.calls)
	}
}

// 系列清单: author 原样送到下游。
func Test音声系列清单_作者送到下游(t *testing.T) {
	v := &fakeVoiceFilter{}
	author := "小烟"
	if _, err := (&Handler{media: &client.MediaClients{Voice: v}}).ListVoiceSeries(adultCtx(),
		api.ListVoiceSeriesRequestObject{Params: api.ListVoiceSeriesParams{Author: &author}}); err != nil {
		t.Fatal(err)
	}
	if v.series.GetAuthorName() != "小烟" {
		t.Fatalf("下游应收到作者=小烟, 实际 %+v", v.series)
	}
}

// 作者排名: voice + author 带 voiceType 时送到下游; 其它组合带了 → 400 且不打下游; 不带 = 空串。
func Test作者排名_按类型计数只认音声作者(t *testing.T) {
	v, av := &fakeVoiceFilter{}, &fakeAvFacet{}
	h := &Handler{media: &client.MediaClients{Voice: v, Av: av}}
	hanmai := api.VoiceTypeHanmai
	resp, err := h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{MediaType: api.MediaTypeVoice,
		Params: api.ListTopFacetValuesParams{Field: api.FacetFieldAuthor, VoiceType: &hanmai}})
	if err != nil {
		t.Fatal(err)
	}
	if v.facet.GetVoiceType() != "hanmai" || v.facet.GetDim() != facetv1.Dim_DIM_AUTHOR {
		t.Fatalf("下游应收到 作者维度 + hanmai, 实际 %+v", v.facet)
	}
	if items := resp.(api.ListTopFacetValues200JSONResponse).Items; len(items) != 1 || items[0].Count != 18 {
		t.Fatalf("计数应照下游给, 实际 %+v", items)
	}
	if _, err := h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{MediaType: api.MediaTypeVoice,
		Params: api.ListTopFacetValuesParams{Field: api.FacetFieldAuthor}}); err != nil || v.facet.GetVoiceType() != "" {
		t.Fatalf("不带 voiceType 应是空串, 实际 %+v err=%v", v.facet, err)
	}
	calls := v.calls
	for _, c := range []struct {
		mt api.MediaType
		f  api.FacetField
	}{
		{api.MediaTypeVoice, api.FacetFieldSeries},
		{api.MediaTypeAv, api.FacetFieldActress},
	} {
		_, err := h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{MediaType: c.mt,
			Params: api.ListTopFacetValuesParams{Field: c.f, VoiceType: &hanmai}})
		if code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s + %s 带 voiceType 应 400, 实际 %v", c.mt, c.f, err)
		}
	}
	if v.calls != calls || av.calls != 0 {
		t.Fatalf("voiceType 用错地方时不该打下游, 实际 voice %d→%d av %d", calls, v.calls, av.calls)
	}
}
