package browse

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	"github.com/bukahou/geass/gen/media/clip/v1/clipv1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	"github.com/bukahou/geass/gen/media/tag/v1/tagv1connect"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ===== 能力表 =====

// 表就是两个端点的全部语义: 六类、每个维度都能在 top-facets 取值、在 by-facet 点进去; 默认排序人人有;
// 发行日靠不住的类型不给年份与发布排序; 维度都有中文名, maker 在 av / uraanime 不同名。
func Test组合筛选能力表(t *testing.T) {
	want := []api.MediaType{api.MediaTypeMovie, api.MediaTypeDrama, api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip}
	if len(browseFilterCaps) != len(want) {
		t.Fatalf("应正好是 %v, 实际 %d 类", want, len(browseFilterCaps))
	}
	for _, mt := range want {
		c, ok := browseFilterCaps[mt]
		if !ok {
			t.Fatalf("%s 不在表里", mt)
		}
		if len(c.orders) == 0 || c.orders[0] != api.BrowseOrderAddedDesc {
			t.Errorf("%s: 第一个排序 (默认) 应是 added_desc, 实际 %v", mt, c.orders)
		}
		for _, o := range c.orders {
			if !o.Valid() || browseOrderLabels[o] == "" {
				t.Errorf("%s: 排序 %s 不合法或没有中文名", mt, o)
			}
		}
		rated := mt == api.MediaTypeMovie || mt == api.MediaTypeDrama
		if slices.Contains(c.orders, api.BrowseOrderRatingDesc) != rated {
			t.Errorf("%s: 只有 movie / drama 有评分排序", mt)
		}
		if !shared.ReleaseDateReliable(mt) && (c.years != yearsNone || slices.Contains(c.orders, api.BrowseOrderReleaseDesc)) {
			t.Errorf("%s 的发行日靠不住, 不该给年份筛选或发布排序", mt)
		}
		if shared.ReleaseDateReliable(mt) && c.years == yearsNone {
			t.Errorf("%s 的发行日靠得住, 应能按年份筛", mt)
		}
		if len(c.facets) == 0 {
			t.Errorf("%s 没有维度", mt)
		}
		for _, f := range c.facets {
			if _, ok := topFacetDim(mt, f); !ok {
				t.Errorf("%s+%s: top-facets 取不到取值 (不在 topFacetDim 表里)", mt, f)
			}
			if !shared.FacetSupported(mt, f) || f == api.FacetFieldTag {
				t.Errorf("%s+%s: by-facet 点不进去 (或是 tag)", mt, f)
			}
			if filterFacetLabelOf(mt, f) == "" {
				t.Errorf("%s+%s 没有中文名", mt, f)
			}
		}
	}
	if browseFilterCaps[api.MediaTypeMovie].years != yearsByDecade {
		t.Error("movie 按年代筛")
	}
	if a, u := filterFacetLabelOf(api.MediaTypeAv, api.FacetFieldMaker), filterFacetLabelOf(api.MediaTypeUraanime, api.FacetFieldMaker); a != "厂牌" || u != "制作" {
		t.Errorf("maker: av 应「厂牌」、uraanime 应「制作」, 实际 %q / %q", a, u)
	}
	if l := filterFacetLabelOf(api.MediaTypeAv, api.FacetFieldLabel); l != "品牌" {
		t.Errorf("label 应「品牌」, 实际 %q", l)
	}
}

// 私密年份柱图与组合筛选读同一个「发行日靠得住」的判据。
func Test私密年份柱图_只收发行日靠得住的类型(t *testing.T) {
	for _, mt := range privateYearChart.types {
		if !shared.ReleaseDateReliable(mt) {
			t.Errorf("%s 的发行日靠不住, 不该进私密年份柱图", mt)
		}
	}
}

// ===== 条件校验 =====

func ptr[T any](v T) *T { return &v }

// 不合法的一律 400, ⛔ 不静默取一边、不回落默认值。
func Test组合筛选_不合法的条件400(t *testing.T) {
	many := make([]int64, maxFacetTags+1)
	cases := []struct {
		name string
		mt   api.MediaType
		in   api.BrowseQueryInput
	}{
		{"不认识的 order", api.MediaTypeAv, api.BrowseQueryInput{Order: ptr(api.BrowseOrder("popular"))}},
		{"这一类没有的排序", api.MediaTypeAv, api.BrowseQueryInput{Order: ptr(api.BrowseOrderRatingDesc)}},
		{"clip 不给发布排序", api.MediaTypeClip, api.BrowseQueryInput{Order: ptr(api.BrowseOrderReleaseDesc)}},
		{"题材与没有题材同给", api.MediaTypeAv, api.BrowseQueryInput{TagIds: &[]int64{1}, NoTags: ptr(true)}},
		{"题材超过上限", api.MediaTypeAv, api.BrowseQueryInput{TagIds: &many}},
		{"年份与年份未知同给", api.MediaTypeAv, api.BrowseQueryInput{Years: &[]int{2024}, YearUnknown: ptr(true)}},
		{"年代与年份未知同给", api.MediaTypeMovie, api.BrowseQueryInput{Decades: &[]int{1990}, YearUnknown: ptr(true)}},
		{"movie 不收单年", api.MediaTypeMovie, api.BrowseQueryInput{Years: &[]int{1994}}},
		{"av 不收年代", api.MediaTypeAv, api.BrowseQueryInput{Decades: &[]int{1990}}},
		{"年代不是 10 的倍数", api.MediaTypeMovie, api.BrowseQueryInput{Decades: &[]int{1995}}},
		{"年份不合法", api.MediaTypeAv, api.BrowseQueryInput{Years: &[]int{0}}},
		{"clip 不能按年份筛", api.MediaTypeClip, api.BrowseQueryInput{Years: &[]int{2026}}},
		{"clip 不能按年份未知筛", api.MediaTypeClip, api.BrowseQueryInput{YearUnknown: ptr(true)}},
		{"不认识的维度", api.MediaTypeAv, api.BrowseQueryInput{Facet: &api.BrowseFacetFilter{Field: "brand", Value: "x"}}},
		{"这一类没有的维度", api.MediaTypeAv, api.BrowseQueryInput{Facet: &api.BrowseFacetFilter{Field: api.FacetFieldDirector, Value: "x"}}},
		{"题材不走维度", api.MediaTypeAv, api.BrowseQueryInput{Facet: &api.BrowseFacetFilter{Field: api.FacetFieldTag, Value: "1"}}},
		{"维度值为空", api.MediaTypeAv, api.BrowseQueryInput{Facet: &api.BrowseFacetFilter{Field: api.FacetFieldMaker, Value: " "}}},
	}
	for _, c := range cases {
		_, err := browseFilterCaps[c.mt].filterOf(c.mt, &c.in)
		if code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", c.name, err)
		}
	}
}

// 合法的条件原样送下游: 不给 order = 入库倒序; 年代展开成十个年份; 维度翻成下游维度。
func Test组合筛选_条件送下游(t *testing.T) {
	f, err := browseFilterCaps[api.MediaTypeMovie].filterOf(api.MediaTypeMovie, &api.BrowseQueryInput{
		Decades: &[]int{1990, 2020}, TagIds: &[]int64{3, 3, 5},
		Facet: &api.BrowseFacetFilter{Field: api.FacetFieldCountry, Value: "US"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.GetSort() != facetv1.Sort_SORT_ADDED_DESC {
		t.Errorf("不给 order 应是入库倒序, 实际 %v", f.GetSort())
	}
	if len(f.GetYears()) != 20 || f.GetYears()[0] != 1990 || f.GetYears()[9] != 1999 || f.GetYears()[19] != 2029 {
		t.Errorf("年代应展开成 1990–1999 与 2020–2029, 实际 %v", f.GetYears())
	}
	if f.GetDim() != facetv1.Dim_DIM_COUNTRY || f.GetValue() != "US" || len(f.GetTagIds()) != 3 {
		t.Errorf("维度 / 题材送错: %+v", f)
	}
	f, err = browseFilterCaps[api.MediaTypeAv].filterOf(api.MediaTypeAv, &api.BrowseQueryInput{
		Order: ptr(api.BrowseOrderReleaseDesc), NoTags: ptr(true), YearUnknown: ptr(true),
		Facet: &api.BrowseFacetFilter{Field: api.FacetFieldLabel, Value: "SODstar"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.GetSort() != facetv1.Sort_SORT_RELEASE_DESC || !f.GetNoTags() || !f.GetYearUnknown() || f.GetDim() != facetv1.Dim_DIM_LABEL || f.GetValue() != "SODstar" {
		t.Errorf("条件送错: %+v", f)
	}
	// false 与不给相同 (不加条件), 不算与另一边互斥
	if _, err := browseFilterCaps[api.MediaTypeAv].filterOf(api.MediaTypeAv, &api.BrowseQueryInput{
		TagIds: &[]int64{1}, NoTags: ptr(false), Years: &[]int{2024}, YearUnknown: ptr(false),
	}); err != nil {
		t.Errorf("noTags / yearUnknown 为 false 时不该 400: %v", err)
	}
}

// ===== 筛选项 =====

// 年代 = 这十年各年之和 (与请求里年代的展开同一个规则); 题材名照给, 没名字的是空串; clip 没有年份项。
func Test筛选项_由计数拼出(t *testing.T) {
	counts := &facetv1.FilterCounts{
		Tags:          []*facetv1.TagIdCount{{TagId: 5, Count: 9}, {TagId: 7, Count: 2}},
		UntaggedCount: 4,
		Years: []*facetv1.YearCount{
			{Year: 1972, Count: 1}, {Year: 1990, Count: 1}, {Year: 1999, Count: 2}, {Year: 2020, Count: 4}, {Year: 2026, Count: 15},
		},
		UnknownYearCount: 3,
	}
	names := map[int64]string{5: "犯罪"}
	movie := browseFilterCaps[api.MediaTypeMovie].options(api.MediaTypeMovie, counts, names)
	if movie.Years == nil || movie.Years.Unit != api.BrowseYearOptionsUnitDecade {
		t.Fatalf("movie 应按年代, 实际 %+v", movie.Years)
	}
	wantDecades := []api.BrowseYearOption{{Value: 1970, Count: 1}, {Value: 1990, Count: 3}, {Value: 2020, Count: 19}}
	if !slices.Equal(movie.Years.Items, wantDecades) || movie.Years.UnknownYearCount != 3 {
		t.Errorf("年代应 %v (未知 3), 实际 %v (未知 %d)", wantDecades, movie.Years.Items, movie.Years.UnknownYearCount)
	}
	if len(movie.Tags) != 2 || movie.Tags[0] != (api.BrowseTagOption{Id: 5, Name: "犯罪", Count: 9}) || movie.Tags[1].Name != "" {
		t.Errorf("题材不对: %+v", movie.Tags)
	}
	if movie.UntaggedCount != 4 || len(movie.Orders) != 3 || movie.Orders[2].Label != "评分最高" {
		t.Errorf("没有题材 / 排序不对: %+v", movie)
	}
	if len(movie.Facets) != 3 || movie.Facets[0].Selection != api.BrowseFacetOptionSelectionSingle || movie.Facets[0].Label != "导演" {
		t.Errorf("维度不对: %+v", movie.Facets)
	}

	av := browseFilterCaps[api.MediaTypeAv].options(api.MediaTypeAv, counts, names)
	if av.Years == nil || av.Years.Unit != api.BrowseYearOptionsUnitYear || len(av.Years.Items) != 5 || av.Years.Items[4] != (api.BrowseYearOption{Value: 2026, Count: 15}) {
		t.Errorf("av 应按单年原样给, 实际 %+v", av.Years)
	}
	clip := browseFilterCaps[api.MediaTypeClip].options(api.MediaTypeClip, counts, names)
	if clip.Years != nil {
		t.Errorf("clip 不该有年份项, 实际 %+v", clip.Years)
	}
	if len(clip.Orders) != 1 || clip.Facets[0].Label != "出演" {
		t.Errorf("clip 只有入库排序、维度叫「出演」, 实际 %+v", clip)
	}
}

// ===== 端点 =====

// 私密类型两个端点都要 content:adult: 访客 401、无权限 403, 且在取数之前 (media 为 nil, 打下游就 panic)。
func Test组合筛选_私密类型门禁(t *testing.T) {
	h := &Handler{}
	guest := context.Background()
	noAdult := shared.WithPermissionSet(context.Background())
	for _, mt := range []api.MediaType{api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip} {
		for ctxName, c := range map[string]struct {
			ctx  context.Context
			want connect.Code
		}{"访客": {guest, connect.CodeUnauthenticated}, "无权限": {noAdult, connect.CodePermissionDenied}} {
			_, err := h.QueryBrowseByType(c.ctx, api.QueryBrowseByTypeRequestObject{MediaType: mt, Body: &api.BrowseQueryInput{}})
			if code(t, err) != c.want {
				t.Errorf("%s query %s: 应 %v, 实际 %v", mt, ctxName, c.want, err)
			}
			_, err = h.GetBrowseFilterOptions(c.ctx, api.GetBrowseFilterOptionsRequestObject{MediaType: mt})
			if code(t, err) != c.want {
				t.Errorf("%s filter-options %s: 应 %v, 实际 %v", mt, ctxName, c.want, err)
			}
		}
	}
}

// 表外的类型 400 (anime 有自己的 query; voice / album / 认不出的值同样), 也在取数之前。
func Test组合筛选_表外类型400(t *testing.T) {
	h := &Handler{}
	for _, mt := range []api.MediaType{api.MediaTypeAnime, api.MediaTypeVoice, api.MediaTypeAlbum, api.MediaTypeSong, "foo"} {
		if _, err := h.QueryBrowseByType(adultCtx(), api.QueryBrowseByTypeRequestObject{MediaType: mt, Body: &api.BrowseQueryInput{}}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("query %s 应 400, 实际 %v", mt, err)
		}
		if _, err := h.GetBrowseFilterOptions(adultCtx(), api.GetBrowseFilterOptionsRequestObject{MediaType: mt}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("filter-options %s 应 400, 实际 %v", mt, err)
		}
	}
}

// limit / cursor 不合法 400, ⛔ 不回落到默认值 (也在取数之前)。
func Test组合筛选_翻页参数400(t *testing.T) {
	h := &Handler{}
	bad := shared.EncodeOffsetCursor(20)
	for name, in := range map[string]api.BrowseQueryInput{
		"limit 0":     {Limit: ptr(0)},
		"limit 51":    {Limit: ptr(51)},
		"乱写的 cursor":  {Cursor: ptr("abc")},
		"翻页时换了 limit": {Limit: ptr(30), Cursor: &bad},
	} {
		in := in
		if _, err := h.QueryBrowseByType(adultCtx(), api.QueryBrowseByTypeRequestObject{MediaType: api.MediaTypeAv, Body: &in}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s 应 400, 实际 %v", name, err)
		}
	}
}

// 假下游: 六类各记下 ListByFilter 收到的条件, 回一页 2 张、总数 37; GetFilterCounts 回同一份计数。
var filterCountsFixture = &facetv1.FilterCounts{
	Tags: []*facetv1.TagIdCount{{TagId: 5, Count: 3}}, UntaggedCount: 1,
	Years: []*facetv1.YearCount{{Year: 2024, Count: 2}}, UnknownYearCount: 2,
}

type filterSpy struct{ got *facetv1.Filter }

type fakeMovieFilter struct {
	moviev1connect.MovieServiceClient
	*filterSpy
}

func (f fakeMovieFilter) ListByFilter(_ context.Context, r *connect.Request[moviev1.ListByFilterRequest]) (*connect.Response[moviev1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	return connect.NewResponse(&moviev1.ListByFilterResponse{Page: &moviev1.Page{Items: []*moviev1.Movie{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeMovieFilter) GetFilterCounts(context.Context, *connect.Request[moviev1.GetFilterCountsRequest]) (*connect.Response[moviev1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&moviev1.GetFilterCountsResponse{Counts: filterCountsFixture}), nil
}

type fakeDramaFilter struct {
	dramav1connect.DramaServiceClient
	*filterSpy
}

func (f fakeDramaFilter) ListByFilter(_ context.Context, r *connect.Request[dramav1.ListByFilterRequest]) (*connect.Response[dramav1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	return connect.NewResponse(&dramav1.ListByFilterResponse{Page: &dramav1.Page{Items: []*dramav1.Drama{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeDramaFilter) GetFilterCounts(context.Context, *connect.Request[dramav1.GetFilterCountsRequest]) (*connect.Response[dramav1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&dramav1.GetFilterCountsResponse{Counts: filterCountsFixture}), nil
}

type fakeAVFilter struct {
	avv1connect.AVServiceClient
	*filterSpy
}

func (f fakeAVFilter) ListByFilter(_ context.Context, r *connect.Request[avv1.ListByFilterRequest]) (*connect.Response[avv1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	return connect.NewResponse(&avv1.ListByFilterResponse{Page: &avv1.Page{Items: []*avv1.AV{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeAVFilter) GetFilterCounts(context.Context, *connect.Request[avv1.GetFilterCountsRequest]) (*connect.Response[avv1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&avv1.GetFilterCountsResponse{Counts: filterCountsFixture}), nil
}

type fakeUraFilter struct {
	uraanimev1connect.UraAnimeServiceClient
	*filterSpy
}

func (f fakeUraFilter) ListByFilter(_ context.Context, r *connect.Request[uraanimev1.ListByFilterRequest]) (*connect.Response[uraanimev1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	return connect.NewResponse(&uraanimev1.ListByFilterResponse{Page: &uraanimev1.Page{Items: []*uraanimev1.UraAnime{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeUraFilter) GetFilterCounts(context.Context, *connect.Request[uraanimev1.GetFilterCountsRequest]) (*connect.Response[uraanimev1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&uraanimev1.GetFilterCountsResponse{Counts: filterCountsFixture}), nil
}

type fakeThreedFilter struct {
	threedv1connect.ThreedServiceClient
	*filterSpy
}

func (f fakeThreedFilter) ListByFilter(_ context.Context, r *connect.Request[threedv1.ListByFilterRequest]) (*connect.Response[threedv1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	return connect.NewResponse(&threedv1.ListByFilterResponse{Page: &threedv1.Page{Items: []*threedv1.Threed{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeThreedFilter) GetFilterCounts(context.Context, *connect.Request[threedv1.GetFilterCountsRequest]) (*connect.Response[threedv1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&threedv1.GetFilterCountsResponse{Counts: filterCountsFixture}), nil
}

type fakeClipFilter struct {
	clipv1connect.ClipServiceClient
	*filterSpy
}

func (f fakeClipFilter) ListByFilter(_ context.Context, r *connect.Request[clipv1.ListByFilterRequest]) (*connect.Response[clipv1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	return connect.NewResponse(&clipv1.ListByFilterResponse{Page: &clipv1.Page{Items: []*clipv1.Clip{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeClipFilter) GetFilterCounts(context.Context, *connect.Request[clipv1.GetFilterCountsRequest]) (*connect.Response[clipv1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&clipv1.GetFilterCountsResponse{Counts: filterCountsFixture}), nil
}

type fakeTagNamesErr struct{ tagv1connect.TagServiceClient }

func (fakeTagNamesErr) ListByIDs(context.Context, *connect.Request[tagv1.ListByIDsRequest]) (*connect.Response[tagv1.ListByIDsResponse], error) {
	return nil, connect.NewError(connect.CodeUnavailable, nil)
}

// 路由表: 六类各走自己的 ListByFilter / GetFilterCounts, 条件原样送下, total 是下游的总数。
func Test组合筛选_每类走自己的下游(t *testing.T) {
	spy := &filterSpy{}
	h := &Handler{media: &client.MediaClients{
		Movie: fakeMovieFilter{filterSpy: spy}, Drama: fakeDramaFilter{filterSpy: spy}, Av: fakeAVFilter{filterSpy: spy},
		UraAnime: fakeUraFilter{filterSpy: spy}, Threed: fakeThreedFilter{filterSpy: spy}, Clip: fakeClipFilter{filterSpy: spy},
		Tag: fakeTagNames{},
	}}
	for mt, c := range browseFilterCaps {
		spy.got = nil
		in := api.BrowseQueryInput{Limit: ptr(2), Facet: &api.BrowseFacetFilter{Field: c.facets[0], Value: "v"}}
		resp, err := h.QueryBrowseByType(adultCtx(), api.QueryBrowseByTypeRequestObject{MediaType: mt, Body: &in})
		if err != nil {
			t.Fatalf("%s: %v", mt, err)
		}
		page := api.MediaCardPage(resp.(api.QueryBrowseByType200JSONResponse))
		if spy.got == nil || spy.got.GetValue() != "v" {
			t.Errorf("%s: 下游没收到条件 %+v", mt, spy.got)
		}
		if len(page.Items) != 2 || page.Total == nil || *page.Total != 37 || page.NextCursor == nil {
			t.Errorf("%s: 应 2 张、total 37、有下一页, 实际 %+v", mt, page)
		}
		opt, err := h.GetBrowseFilterOptions(adultCtx(), api.GetBrowseFilterOptionsRequestObject{MediaType: mt})
		if err != nil {
			t.Fatalf("%s filter-options: %v", mt, err)
		}
		o := api.BrowseFilterOptions(opt.(api.GetBrowseFilterOptions200JSONResponse))
		if o.MediaType != mt || len(o.Tags) != 1 || o.Tags[0].Name != "犯罪" || o.UntaggedCount != 1 || len(o.Facets) != len(c.facets) {
			t.Errorf("%s filter-options 不对: %+v", mt, o)
		}
	}
	// 题材名取不到 (tag 服务出错) 时整个报错, ⛔ 不给一排没有名字的题材
	h.media.Tag = fakeTagNamesErr{}
	if _, err := h.GetBrowseFilterOptions(adultCtx(), api.GetBrowseFilterOptionsRequestObject{MediaType: api.MediaTypeAv}); err == nil {
		t.Error("tag 服务出错时应报错")
	}
}

// 公开类型访客可用 (门禁放行)。
func Test组合筛选_公开类型访客可用(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Movie: fakeMovieFilter{filterSpy: &filterSpy{}}, Tag: fakeTagNames{}}}
	if _, err := h.QueryBrowseByType(context.Background(), api.QueryBrowseByTypeRequestObject{MediaType: api.MediaTypeMovie, Body: &api.BrowseQueryInput{}}); err != nil {
		t.Errorf("movie 访客应可用, 实际 %v", err)
	}
	if _, err := h.GetBrowseFilterOptions(context.Background(), api.GetBrowseFilterOptionsRequestObject{MediaType: api.MediaTypeMovie}); err != nil {
		t.Errorf("movie filter-options 访客应可用, 实际 %v", err)
	}
}
