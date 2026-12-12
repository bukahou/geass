package browse

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 假下游: 记下排名 / 品牌列表送下去的请求。嵌入接口占位其余方法 (意外调到会 nil panic)。
type fakeMovieStats struct {
	moviev1connect.MovieServiceClient
	got *moviev1.ListFacetStatsRequest
}

func (f *fakeMovieStats) ListFacetStats(_ context.Context, r *connect.Request[moviev1.ListFacetStatsRequest]) (*connect.Response[moviev1.ListFacetStatsResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&moviev1.ListFacetStatsResponse{Items: []*facetv1.FacetStat{
		{Value: "US", Count: 49, ImageUrl: "https://cdn/b.jpg"},
		{Value: "GB", Count: 3},
	}}), nil
}

type fakeDramaStats struct {
	dramav1connect.DramaServiceClient
	got *dramav1.ListFacetStatsRequest
}

func (f *fakeDramaStats) ListFacetStats(_ context.Context, r *connect.Request[dramav1.ListFacetStatsRequest]) (*connect.Response[dramav1.ListFacetStatsResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&dramav1.ListFacetStatsResponse{Items: []*facetv1.FacetStat{{Value: "CN", Count: 6}}}), nil
}

type fakeAVLabel struct {
	avv1connect.AVServiceClient
	stats *avv1.ListFacetStatsRequest
	list  *avv1.ListByLabelRequest
}

func (f *fakeAVLabel) ListFacetStats(_ context.Context, r *connect.Request[avv1.ListFacetStatsRequest]) (*connect.Response[avv1.ListFacetStatsResponse], error) {
	f.stats = r.Msg
	return connect.NewResponse(&avv1.ListFacetStatsResponse{Items: []*facetv1.FacetStat{{Value: "SODSTAR", Count: 20, FirstYear: 2019, LastYear: 2024}}}), nil
}

func (f *fakeAVLabel) ListByLabel(_ context.Context, r *connect.Request[avv1.ListByLabelRequest]) (*connect.Response[avv1.ListByLabelResponse], error) {
	f.list = r.Msg
	return connect.NewResponse(&avv1.ListByLabelResponse{Page: &avv1.Page{Items: []*avv1.AV{{Id: 5, Title: "t", Code: "ABC-001"}}}}), nil
}

type fakeUraLabel struct {
	uraanimev1connect.UraAnimeServiceClient
	stats *uraanimev1.ListFacetStatsRequest
	list  *uraanimev1.ListByLabelRequest
}

func (f *fakeUraLabel) ListFacetStats(_ context.Context, r *connect.Request[uraanimev1.ListFacetStatsRequest]) (*connect.Response[uraanimev1.ListFacetStatsResponse], error) {
	f.stats = r.Msg
	return connect.NewResponse(&uraanimev1.ListFacetStatsResponse{Items: []*facetv1.FacetStat{{Value: "Pink Pineapple", Count: 104}}}), nil
}

func (f *fakeUraLabel) ListByLabel(_ context.Context, r *connect.Request[uraanimev1.ListByLabelRequest]) (*connect.Response[uraanimev1.ListByLabelResponse], error) {
	f.list = r.Msg
	return connect.NewResponse(&uraanimev1.ListByLabelResponse{Page: &uraanimev1.Page{}}), nil
}

func topFacets(t *testing.T, h *Handler, ctx context.Context, mt api.MediaType, f api.FacetField) api.ListTopFacetValues200JSONResponse {
	t.Helper()
	resp, err := h.ListTopFacetValues(ctx, api.ListTopFacetValuesRequestObject{MediaType: mt, Params: api.ListTopFacetValuesParams{Field: f}})
	if err != nil {
		t.Fatalf("%s+%s: %v", mt, f, err)
	}
	return resp.(api.ListTopFacetValues200JSONResponse)
}

// movie 的导演 / 演员 / 国家与 drama 的国家: 各自走本类型的 ListFacetStats, 维度对、多取一个 (判断下一页);
// 取值、作品数、配图原样给, 公开类型不带年份跨度。
func Test公开类型排名_走ListFacetStats(t *testing.T) {
	movie, drama := &fakeMovieStats{}, &fakeDramaStats{}
	h := &Handler{media: &client.MediaClients{Movie: movie, Drama: drama}}
	for f, want := range map[api.FacetField]facetv1.Dim{
		api.FacetFieldDirector: facetv1.Dim_DIM_DIRECTOR,
		api.FacetFieldActor:    facetv1.Dim_DIM_ACTOR,
		api.FacetFieldCountry:  facetv1.Dim_DIM_COUNTRY,
	} {
		page := topFacets(t, h, context.Background(), api.MediaTypeMovie, f)
		if movie.got.GetDim() != want || movie.got.GetLimit() != topFacetsDefault+1 {
			t.Errorf("movie+%s: 下游应收到 %s limit=%d, 实际 %+v", f, want, topFacetsDefault+1, movie.got)
		}
		if len(page.Items) != 2 || page.Items[0].Value != "US" || page.Items[0].Count != 49 ||
			page.Items[0].ImageUrl == nil || *page.Items[0].ImageUrl != "https://cdn/b.jpg" ||
			page.Items[1].ImageUrl != nil || page.Items[0].FirstYear != nil {
			t.Errorf("movie+%s: 响应不符 %+v", f, page.Items)
		}
	}
	page := topFacets(t, h, context.Background(), api.MediaTypeDrama, api.FacetFieldCountry)
	if drama.got.GetDim() != facetv1.Dim_DIM_COUNTRY || len(page.Items) != 1 || page.Items[0].Value != "CN" || page.Items[0].Count != 6 {
		t.Fatalf("drama+country: 下游 %+v, 响应 %+v", drama.got, page.Items)
	}
}

// 品牌 (label): 排名走 ListFacetStats(DIM_LABEL); by-facet 走 ListByLabel, 带 tag 时原样成为 tag_ids。
func Test品牌维度_排名与列表(t *testing.T) {
	av, ura := &fakeAVLabel{}, &fakeUraLabel{}
	h := &Handler{media: &client.MediaClients{Av: av, UraAnime: ura}}

	page := topFacets(t, h, adultCtx(), api.MediaTypeAv, api.FacetFieldLabel)
	if av.stats.GetDim() != facetv1.Dim_DIM_LABEL || len(page.Items) != 1 || page.Items[0].Value != "SODSTAR" || page.Items[0].Count != 20 ||
		page.Items[0].FirstYear == nil || *page.Items[0].FirstYear != 2019 {
		t.Fatalf("av+label 排名: 下游 %+v, 响应 %+v", av.stats, page.Items)
	}
	page = topFacets(t, h, adultCtx(), api.MediaTypeUraanime, api.FacetFieldLabel)
	if ura.stats.GetDim() != facetv1.Dim_DIM_LABEL || len(page.Items) != 1 || page.Items[0].Count != 104 {
		t.Fatalf("uraanime+label 排名: 下游 %+v, 响应 %+v", ura.stats, page.Items)
	}

	tag := "7,8,7"
	resp, err := h.BrowseByFacet(adultCtx(), api.BrowseByFacetRequestObject{Params: api.BrowseByFacetParams{
		MediaType: api.MediaTypeAv, Field: api.FacetFieldLabel, Value: "SODSTAR", Tag: &tag}})
	if err != nil {
		t.Fatal(err)
	}
	if av.list.GetLabel() != "SODSTAR" || len(av.list.GetTagIds()) != 2 || av.list.GetTagIds()[1] != 8 {
		t.Fatalf("av+label: 下游应收到 label=SODSTAR tag_ids=[7 8], 实际 %+v", av.list)
	}
	if items := resp.(api.BrowseByFacet200JSONResponse).Items; len(items) != 1 || items[0].MediaId != 5 {
		t.Fatalf("av+label: 卡片应原样给, 实际 %+v", items)
	}
	if _, err := h.BrowseByFacet(adultCtx(), api.BrowseByFacetRequestObject{Params: api.BrowseByFacetParams{
		MediaType: api.MediaTypeUraanime, Field: api.FacetFieldLabel, Value: "Pink Pineapple"}}); err != nil {
		t.Fatal(err)
	}
	if ura.list.GetLabel() != "Pink Pineapple" || len(ura.list.GetTagIds()) != 0 {
		t.Fatalf("uraanime+label: 下游应收到 label=Pink Pineapple 且不带 tag, 实际 %+v", ura.list)
	}
}

// 品牌维度的门禁与其它私密维度相同: 访客 401、登录无权限 403, 都在取数之前 (media 为 nil, 打下游就 panic)。
func Test品牌维度_门禁(t *testing.T) {
	h := &Handler{}
	guest := shared.WithPermissions(context.Background(), http.Header{}, nil)
	noPerm := shared.WithPermissionSet(context.Background())
	for _, mt := range []api.MediaType{api.MediaTypeAv, api.MediaTypeUraanime} {
		calls := map[string]func(context.Context) error{
			"top-facets": func(ctx context.Context) error {
				_, err := h.ListTopFacetValues(ctx, api.ListTopFacetValuesRequestObject{MediaType: mt, Params: api.ListTopFacetValuesParams{Field: api.FacetFieldLabel}})
				return err
			},
			"by-facet": func(ctx context.Context) error {
				_, err := h.BrowseByFacet(ctx, api.BrowseByFacetRequestObject{Params: api.BrowseByFacetParams{MediaType: mt, Field: api.FacetFieldLabel, Value: "x"}})
				return err
			},
			"facet-summary": func(ctx context.Context) error {
				_, err := h.GetFacetSummary(ctx, api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{MediaType: mt, Field: api.FacetFieldLabel, Value: "x"}})
				return err
			},
		}
		for name, call := range calls {
			if err := call(guest); code(t, err) != connect.CodeUnauthenticated {
				t.Errorf("%s %s: 访客应 401, 实际 %v", mt, name, err)
			}
			if err := call(noPerm); code(t, err) != connect.CodePermissionDenied {
				t.Errorf("%s %s: 登录但无权限应 403, 实际 %v", mt, name, err)
			}
		}
	}
}

// 公开类型没有维度页说明: movie 的排名维度不因为进了排名表就变成能说明 (400, 不打下游)。
func Test公开排名维度_没有维度说明(t *testing.T) {
	h := &Handler{}
	for _, f := range []api.FacetField{api.FacetFieldCountry, api.FacetFieldActor, api.FacetFieldDirector} {
		_, err := h.GetFacetSummary(context.Background(), api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
			MediaType: api.MediaTypeMovie, Field: f, Value: "US"}})
		if code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("movie+%s 的说明应 400, 实际 %v", f, err)
		}
	}
}
