package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 维度统计 / 说明表里的每个组合都必须是 by-facet 支持的 —— 图块与说明点进去要能跳。
func Test私密维度表_都能点进byFacet(t *testing.T) {
	for mt, fields := range privateFacetDims {
		if !shared.IsAdultType(mt) {
			t.Errorf("%s 不是私密类型, 不该在 privateFacetDims 里", mt)
		}
		for f := range fields {
			if !shared.FacetSupported(mt, f) || f == api.FacetFieldTag {
				t.Errorf("%s+%s 有统计, 但 by-facet 不支持 (或是 tag) —— 点了会 400", mt, f)
			}
		}
	}
}

// 公开类型的排名表: 只放公开类型 (说明只有私密类型有, 它不进 privateFacetDims), 且每个组合都能点进 by-facet。
func Test公开排名表_都能点进byFacet(t *testing.T) {
	n := 0
	for mt, fields := range publicFacetDims {
		if shared.IsAdultType(mt) {
			t.Errorf("%s 是私密类型, 应放在 privateFacetDims", mt)
		}
		for f := range fields {
			n++
			if !shared.FacetSupported(mt, f) || f == api.FacetFieldTag {
				t.Errorf("%s+%s 有排名, 但 by-facet 不支持 (或是 tag) —— 点了会 400", mt, f)
			}
		}
	}
	if n != 4 {
		t.Fatalf("应是 movie 导演 / 演员 / 国家与 drama 国家 4 个组合, 实际 %d", n)
	}
}

// tag 组合筛选: 公开类型 400 (下游没有这个条件, 当作没带会返回不加筛选的结果); 私密类型照 field=tag 的写法解析。
func Test组合筛选_只认私密类型(t *testing.T) {
	raw := "3,1,3"
	if _, err := facetTagFilter(api.MediaTypeAnime, &raw); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("公开类型带 tag 应 400, 实际 %v", err)
	}
	ids, err := facetTagFilter(api.MediaTypeAv, &raw)
	if err != nil || len(ids) != 2 || ids[0] != 3 || ids[1] != 1 {
		t.Fatalf("私密类型应解析成去重的 [3 1], 实际 %v %v", ids, err)
	}
	if ids, err := facetTagFilter(api.MediaTypeAnime, nil); err != nil || ids != nil {
		t.Fatalf("不带 tag 应原样放行, 实际 %v %v", ids, err)
	}
	// field=tag 时并成一组 AND, 去重
	got, err := tagIDsWith("1,5", []int64{5, 9})
	if err != nil || len(got) != 3 || got[2] != 9 {
		t.Fatalf("合并应是 [1 5 9], 实际 %v %v", got, err)
	}
	many := make([]int64, maxFacetTags)
	for i := range many {
		many[i] = int64(100 + i)
	}
	if _, err := tagIDsWith("1", many); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("合并后超过 %d 个应 400, 实际 %v", maxFacetTags, err)
	}
}

// 假 av 下游: 记下 by-facet 送下去的 tag_ids。嵌入接口占位其余方法 (意外调到会 nil panic)。
type fakeAVFacet struct {
	avv1connect.AVServiceClient
	got *avv1.ListByActressRequest
}

func (f *fakeAVFacet) ListByActress(_ context.Context, r *connect.Request[avv1.ListByActressRequest]) (*connect.Response[avv1.ListByActressResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&avv1.ListByActressResponse{Page: &avv1.Page{}}), nil
}

// by-facet 的 tag 参数原样成为下游的 tag_ids (维度条件不变)。
func Test组合筛选_送到下游(t *testing.T) {
	av := &fakeAVFacet{}
	h := &Handler{media: &client.MediaClients{Av: av}}
	tag := "7,8"
	_, err := h.BrowseByFacet(adultCtx(), api.BrowseByFacetRequestObject{Params: api.BrowseByFacetParams{
		MediaType: api.MediaTypeAv, Field: api.FacetFieldActress, Value: "神木麗", Tag: &tag}})
	if err != nil {
		t.Fatal(err)
	}
	if av.got.GetActress() != "神木麗" || len(av.got.GetTagIds()) != 2 || av.got.GetTagIds()[1] != 8 {
		t.Fatalf("下游应收到 actress=神木麗 tag_ids=[7 8], 实际 %+v", av.got)
	}
}

// 新的私密端点: 无权者 403, 且在取数之前 (media 为 nil, 打下游就 panic)。
func Test私密新端点_门禁(t *testing.T) {
	h := &Handler{}
	noAdult := shared.WithPermissionSet(context.Background())
	private := api.ContentDomainPrivate
	if _, err := h.ListVoiceSeries(noAdult, api.ListVoiceSeriesRequestObject{}); code(t, err) != connect.CodePermissionDenied {
		t.Errorf("voice/series 无权者应 403, 实际 %v", err)
	}
	if _, err := h.GetFeatured(noAdult, api.GetFeaturedRequestObject{Params: api.GetFeaturedParams{Domain: &private}}); code(t, err) != connect.CodePermissionDenied {
		t.Errorf("featured?domain=private 无权者应 403, 实际 %v", err)
	}
	if _, err := h.GetFacetSummary(noAdult, api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
		MediaType: api.MediaTypeAv, Field: api.FacetFieldActress, Value: "x"}}); code(t, err) != connect.CodePermissionDenied {
		t.Errorf("facet-summary 无权者应 403, 实际 %v", err)
	}
	// 公开类型: 门禁放行后按组合判 400 (公开类型没有维度说明)
	if _, err := h.GetFacetSummary(noAdult, api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
		MediaType: api.MediaTypeAnime, Field: api.FacetFieldStudio, Value: "x"}}); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("facet-summary 公开类型应 400, 实际 %v", err)
	}
}

// 私密主打位: 有剧照的在前, 各自保持下游顺序; 不够 n 张时用没有剧照的补。
func Test私密主打位_有剧照的优先(t *testing.T) {
	b := "https://cdn/s.jpg"
	cards := []api.MediaCard{{MediaId: 1}, {MediaId: 2, BackdropUrl: &b}, {MediaId: 3}, {MediaId: 4, BackdropUrl: &b}}
	got := preferBackdrop(cards, 3)
	if len(got) != 3 || got[0].MediaId != 2 || got[1].MediaId != 4 || got[2].MediaId != 1 {
		t.Fatalf("应是 [2 4 1], 实际 %+v", got)
	}
}

// 代表作: av / uraanime / threed 要有剧照 (backdropUrl) 才合格, clip 有封面即可。
func Test代表作_私密类型的图(t *testing.T) {
	b := "https://cdn/s.jpg"
	cases := []struct {
		c    api.MediaCard
		want bool
	}{
		{api.MediaCard{MediaType: api.MediaTypeAv, CoverUrl: "c"}, false},
		{api.MediaCard{MediaType: api.MediaTypeAv, CoverUrl: "c", BackdropUrl: &b}, true},
		{api.MediaCard{MediaType: api.MediaTypeThreed, CoverUrl: "c"}, false},
		{api.MediaCard{MediaType: api.MediaTypeClip, CoverUrl: "c"}, true},
		{api.MediaCard{MediaType: api.MediaTypeClip}, false},
	}
	for _, c := range cases {
		if got := hasSpotlightImage(c.c); got != c.want {
			t.Errorf("%s backdrop=%v: 应 %v, 实际 %v", c.c.MediaType, c.c.BackdropUrl != nil, c.want, got)
		}
	}
}

// 假 av 下游: 记下维度页说明送下去的请求。
type fakeAVSummary struct {
	avv1connect.AVServiceClient
	got *avv1.GetFacetSummaryRequest
}

func (f *fakeAVSummary) GetFacetSummary(_ context.Context, r *connect.Request[avv1.GetFacetSummaryRequest]) (*connect.Response[avv1.GetFacetSummaryResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&avv1.GetFacetSummaryResponse{Summary: &facetv1.FacetSummary{Count: 4}}), nil
}

// 题材维度的说明: value 按 by-facet 的 tag 写法解析 (去重), 以 DIM_TAG + tag_ids 送下去; 公开类型的题材仍 400。
func Test维度说明_题材维度(t *testing.T) {
	av := &fakeAVSummary{}
	h := &Handler{media: &client.MediaClients{Av: av}}
	resp, err := h.GetFacetSummary(adultCtx(), api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
		MediaType: api.MediaTypeAv, Field: api.FacetFieldTag, Value: "3,1,3"}})
	if err != nil {
		t.Fatal(err)
	}
	if av.got.GetDim() != facetv1.Dim_DIM_TAG || len(av.got.GetTagIds()) != 2 || av.got.GetTagIds()[0] != 3 || av.got.GetTagIds()[1] != 1 {
		t.Fatalf("下游应收到 DIM_TAG + [3 1], 实际 %+v", av.got)
	}
	if out, ok := resp.(api.GetFacetSummary200JSONResponse); !ok || out.Count != 4 {
		t.Fatalf("应原样翻译下游的说明, 实际 %+v", resp)
	}
	if _, err := h.GetFacetSummary(adultCtx(), api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
		MediaType: api.MediaTypeAv, Field: api.FacetFieldTag, Value: "abc"}}); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("题材 value 不是数字应 400, 实际 %v", err)
	}
	if _, err := h.GetFacetSummary(adultCtx(), api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
		MediaType: api.MediaTypeAnime, Field: api.FacetFieldTag, Value: "1"}}); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("公开类型的题材说明应 400, 实际 %v", err)
	}
}
