package browse

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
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

// 表就是两个端点的全部语义: 七类、每个维度都能在 top-facets 取值、在 by-facet 点进去; 默认排序人人有;
// 发行日靠不住的类型不给年份与发布排序; 维度都有中文名, maker 在 av / uraanime 不同名;
// 完结状态只有 anime / drama; clip 没有维度。
func Test组合筛选能力表(t *testing.T) {
	want := []api.MediaType{api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeDrama, api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip}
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
		rated := mt == api.MediaTypeMovie || mt == api.MediaTypeDrama || mt == api.MediaTypeAnime
		if slices.Contains(c.orders, api.BrowseOrderRatingDesc) != rated {
			t.Errorf("%s: 只有 anime / movie / drama 有评分排序", mt)
		}
		if c.completion != (mt == api.MediaTypeAnime || mt == api.MediaTypeDrama) {
			t.Errorf("%s: 只有 anime / drama 能按完结状态筛", mt)
		}
		if !shared.ReleaseDateReliable(mt) && (c.years != yearsNone || slices.Contains(c.orders, api.BrowseOrderReleaseDesc)) {
			t.Errorf("%s 的发行日靠不住, 不该给年份筛选或发布排序", mt)
		}
		if shared.ReleaseDateReliable(mt) && c.years == yearsNone {
			t.Errorf("%s 的发行日靠得住, 应能按年份筛", mt)
		}
		if (len(c.facets) == 0) != (mt == api.MediaTypeClip) {
			t.Errorf("%s: 只有 clip 没有维度, 实际 %v", mt, c.facets)
		}
		for _, f := range c.facets {
			if _, ok := filterFacetDim(mt, f); !ok {
				t.Errorf("%s+%s: 没有下游维度 (filterFacetDim)", mt, f)
			}
			if _, ok := topFacetDim(mt, f); !ok && (mt != api.MediaTypeAnime || f != api.FacetFieldStudio) {
				t.Errorf("%s+%s: top-facets 取不到取值 (不在 topFacetDim 表里)", mt, f)
			}
			if !shared.FacetSupported(mt, f) || f == api.FacetFieldTag {
				t.Errorf("%s+%s: by-facet 点不进去 (或是 tag)", mt, f)
			}
			if shared.FacetLabel(mt, f) == "" {
				t.Errorf("%s+%s 没有中文名", mt, f)
			}
		}
	}
	if browseFilterCaps[api.MediaTypeMovie].years != yearsByDecade {
		t.Error("movie 按年代筛")
	}
	if browseFilterCaps[api.MediaTypeAnime].years != yearsByYear || !slices.Equal(browseFilterCaps[api.MediaTypeAnime].facets, []api.FacetField{api.FacetFieldStudio}) {
		t.Error("anime 按单年筛, 维度只有 studio")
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
	manyFacets := make([]api.BrowseFacetFilter, maxFilterFacets+1)
	for i := range manyFacets {
		manyFacets[i] = api.BrowseFacetFilter{Field: api.FacetFieldMaker, Value: "x"}
	}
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
		{"不认识的维度", api.MediaTypeAv, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: "brand", Value: "x"}}}},
		{"这一类没有的维度", api.MediaTypeAv, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldDirector, Value: "x"}}}},
		{"题材不走维度", api.MediaTypeAv, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldTag, Value: "1"}}}},
		{"维度值为空", api.MediaTypeAv, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldMaker, Value: " "}}}},
		{"clip 不再收出演", api.MediaTypeClip, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldActor, Value: "x"}}}},
		{"av 不能按完结状态筛", api.MediaTypeAv, api.BrowseQueryInput{IsCompleted: ptr(true)}},
		{"movie 不能按完结状态筛 (false 也不行)", api.MediaTypeMovie, api.BrowseQueryInput{IsCompleted: ptr(false)}},
		{"anime 按单年筛, 不收年代", api.MediaTypeAnime, api.BrowseQueryInput{Decades: &[]int{1990}}},
		{"anime 没有导演维度", api.MediaTypeAnime, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldDirector, Value: "x"}}}},
		{"同一维度两次", api.MediaTypeAv, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldMaker, Value: "S1"}, {Field: api.FacetFieldActress, Value: "a"}, {Field: api.FacetFieldMaker, Value: "S2"}}}},
		{"同一维度两次 (值相同也不行)", api.MediaTypeMovie, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldCountry, Value: "US"}, {Field: api.FacetFieldCountry, Value: "US"}}}},
		{"第二个维度这一类没有", api.MediaTypeAv, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldMaker, Value: "S1"}, {Field: api.FacetFieldStudio, Value: "x"}}}},
		{"第二个维度值为空", api.MediaTypeAv, api.BrowseQueryInput{Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldMaker, Value: "S1"}, {Field: api.FacetFieldLabel, Value: ""}}}},
		{"维度超过上限", api.MediaTypeAv, api.BrowseQueryInput{Facets: &manyFacets}},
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
		Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldCountry, Value: "US"}},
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
	if fs := f.GetFacets(); len(fs) != 1 || fs[0].GetDim() != facetv1.Dim_DIM_COUNTRY || fs[0].GetValue() != "US" || len(f.GetTagIds()) != 3 {
		t.Errorf("维度 / 题材送错: %+v", f)
	}
	f, err = browseFilterCaps[api.MediaTypeAv].filterOf(api.MediaTypeAv, &api.BrowseQueryInput{
		Order: ptr(api.BrowseOrderReleaseDesc), NoTags: ptr(true), YearUnknown: ptr(true),
		Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldLabel, Value: "SODstar"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if fs := f.GetFacets(); f.GetSort() != facetv1.Sort_SORT_RELEASE_DESC || !f.GetNoTags() || !f.GetYearUnknown() ||
		len(fs) != 1 || fs[0].GetDim() != facetv1.Dim_DIM_LABEL || fs[0].GetValue() != "SODstar" {
		t.Errorf("条件送错: %+v", f)
	}
	// 不同维度同时给: 全部送下游 (顺序同请求), 每个翻成下游维度
	f, err = browseFilterCaps[api.MediaTypeAv].filterOf(api.MediaTypeAv, &api.BrowseQueryInput{
		Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldActress, Value: "A"}, {Field: api.FacetFieldMaker, Value: "S1"}, {Field: api.FacetFieldLabel, Value: "L"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantFacets := []*facetv1.FacetCondition{{Dim: facetv1.Dim_DIM_ACTRESS, Value: "A"}, {Dim: facetv1.Dim_DIM_MAKER, Value: "S1"}, {Dim: facetv1.Dim_DIM_LABEL, Value: "L"}}
	if fs := f.GetFacets(); len(fs) != len(wantFacets) {
		t.Errorf("三个维度应全部送下游, 实际 %+v", fs)
	} else {
		for i := range fs {
			if !proto.Equal(fs[i], wantFacets[i]) {
				t.Errorf("第 %d 个维度应 %+v, 实际 %+v", i, wantFacets[i], fs[i])
			}
		}
	}
	// false 与不给相同 (不加条件), 不算与另一边互斥
	if _, err := browseFilterCaps[api.MediaTypeAv].filterOf(api.MediaTypeAv, &api.BrowseQueryInput{
		TagIds: &[]int64{1}, NoTags: ptr(false), Years: &[]int{2024}, YearUnknown: ptr(false),
	}); err != nil {
		t.Errorf("noTags / yearUnknown 为 false 时不该 400: %v", err)
	}
	// 完结状态: 给了 false 送下去的是 false (只要连载中), 不给是「没设」(⛔ 不是 false)
	f, err = browseFilterCaps[api.MediaTypeDrama].filterOf(api.MediaTypeDrama, &api.BrowseQueryInput{IsCompleted: ptr(false)})
	if err != nil || f.IsCompleted == nil || *f.IsCompleted {
		t.Errorf("drama isCompleted=false 应送 false, 实际 %v %v", f, err)
	}
	f, err = browseFilterCaps[api.MediaTypeDrama].filterOf(api.MediaTypeDrama, &api.BrowseQueryInput{})
	if err != nil || f.IsCompleted != nil {
		t.Errorf("不给 isCompleted 应是没设, 实际 %v %v", f, err)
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
	valueCounts := map[api.FacetField]int{
		api.FacetFieldDirector: 114, api.FacetFieldActor: 557, api.FacetFieldCountry: 15, api.FacetFieldStudio: 70,
		api.FacetFieldActress: 300, api.FacetFieldMaker: 40, api.FacetFieldLabel: 30, api.FacetFieldSeries: 20,
	}
	options := func(mt api.MediaType, counts *facetv1.FilterCounts) api.BrowseFilterOptions {
		t.Helper()
		o, err := browseFilterCaps[mt].options(mt, counts, names, valueCounts)
		if err != nil {
			t.Fatalf("%s: %v", mt, err)
		}
		return o
	}
	movie := options(api.MediaTypeMovie, counts)
	if movie.Years == nil || movie.Years.Unit != api.BrowseYearUnitDecade {
		t.Fatalf("movie 应按年代, 实际 %+v", movie.Years)
	}
	// 从新到旧
	wantDecades := []api.BrowseYearOption{{Value: 2020, Count: 19}, {Value: 1990, Count: 3}, {Value: 1970, Count: 1}}
	if !slices.Equal(movie.Years.Items, wantDecades) || movie.Years.UnknownYearCount != 3 {
		t.Errorf("年代应 %v (未知 3), 实际 %v (未知 %d)", wantDecades, movie.Years.Items, movie.Years.UnknownYearCount)
	}
	if len(movie.Tags) != 2 || movie.Tags[0] != (api.BrowseTagOption{Id: 5, Name: "犯罪", Count: 9}) || movie.Tags[1].Name != "" {
		t.Errorf("题材不对: %+v", movie.Tags)
	}
	if movie.UntaggedCount != 4 || len(movie.Orders) != 3 || movie.Orders[2].Label != "评分最高" {
		t.Errorf("没有题材 / 排序不对: %+v", movie)
	}
	if len(movie.Facets) != 3 || movie.Facets[0].Selection != api.BrowseFacetSelectionSingle || movie.Facets[0].Label != "导演" {
		t.Errorf("维度不对: %+v", movie.Facets)
	}
	wantMovieFacets := []api.BrowseFacetOption{
		{Field: api.FacetFieldDirector, Label: "导演", Selection: api.BrowseFacetSelectionSingle, ValueCount: 114, MeasureWord: "位"},
		{Field: api.FacetFieldActor, Label: "主演", Selection: api.BrowseFacetSelectionSingle, ValueCount: 557, MeasureWord: "位"},
		{Field: api.FacetFieldCountry, Label: "国家/地区", Selection: api.BrowseFacetSelectionSingle, ValueCount: 15, MeasureWord: "个"},
	}
	if !slices.Equal(movie.Facets, wantMovieFacets) {
		t.Errorf("维度的取值个数 / 量词应 %+v, 实际 %+v", wantMovieFacets, movie.Facets)
	}
	// 缺某个维度的取值个数时报错 (⛔ 不当成 0 个)
	if _, err := browseFilterCaps[api.MediaTypeMovie].options(api.MediaTypeMovie, counts, names, map[api.FacetField]int{api.FacetFieldDirector: 1}); err == nil {
		t.Error("缺维度取值个数时应报错")
	}

	if movie.Completion != nil {
		t.Errorf("movie 不该有完结状态项, 实际 %+v", movie.Completion)
	}
	av := options(api.MediaTypeAv, counts)
	wantYears := []api.BrowseYearOption{{Value: 2026, Count: 15}, {Value: 2020, Count: 4}, {Value: 1999, Count: 2}, {Value: 1990, Count: 1}, {Value: 1972, Count: 1}}
	if av.Years == nil || av.Years.Unit != api.BrowseYearUnitYear || !slices.Equal(av.Years.Items, wantYears) {
		t.Errorf("av 应按单年从新到旧给 %v, 实际 %+v", wantYears, av.Years)
	}
	// 下游给的年份顺序不影响结果 (倒着给也是从新到旧)
	reversed := proto.Clone(counts).(*facetv1.FilterCounts)
	slices.Reverse(reversed.Years)
	if o := options(api.MediaTypeAv, reversed); !slices.Equal(o.Years.Items, wantYears) {
		t.Errorf("下游年份倒序时也应从新到旧, 实际 %+v", o.Years.Items)
	}
	if o := options(api.MediaTypeMovie, reversed); !slices.Equal(o.Years.Items, wantDecades) {
		t.Errorf("下游年份倒序时年代也应从新到旧, 实际 %+v", o.Years.Items)
	}
	clip := options(api.MediaTypeClip, counts)
	if clip.Years != nil {
		t.Errorf("clip 不该有年份项, 实际 %+v", clip.Years)
	}
	if len(clip.Orders) != 1 || clip.Facets == nil || len(clip.Facets) != 0 {
		t.Errorf("clip 只有入库排序、维度是空数组, 实际 %+v", clip)
	}
	if b, _ := json.Marshal(clip); !strings.Contains(string(b), `"facets":[]`) {
		t.Errorf("clip 的 facets 应序列化成空数组 (⛔ 不是 null 或省略): %s", b)
	}

	// 完结状态: anime / drama 固定两项 (已完结、连载中), 部数 0 也给; 下游没给部数时报错 (⛔ 不当成 0)
	withDone := proto.Clone(counts).(*facetv1.FilterCounts)
	withDone.CompletedCount, withDone.OngoingCount = ptr(int32(6)), ptr(int32(0))
	for _, mt := range []api.MediaType{api.MediaTypeAnime, api.MediaTypeDrama} {
		o := options(mt, withDone)
		want := []api.BrowseCompletionOption{{IsCompleted: true, Label: "已完结", Count: 6}, {IsCompleted: false, Label: "连载中", Count: 0}}
		if o.Completion == nil || !slices.Equal(*o.Completion, want) {
			t.Errorf("%s 完结状态应 %v, 实际 %v", mt, want, o.Completion)
		}
		if _, err := browseFilterCaps[mt].options(mt, counts, names, valueCounts); err == nil {
			t.Errorf("%s: 下游没给完结部数时应报错", mt)
		}
	}
	if o := options(api.MediaTypeAnime, withDone); len(o.Facets) != 1 || o.Facets[0].Label != "工作室" || o.Years == nil || o.Years.Unit != api.BrowseYearUnitYear {
		t.Errorf("anime: 维度只有工作室、按单年, 实际 %+v", o)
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

// 表外的类型 400 (voice / album / 认不出的值), 也在取数之前。
func Test组合筛选_表外类型400(t *testing.T) {
	h := &Handler{}
	for _, mt := range []api.MediaType{api.MediaTypeVoice, api.MediaTypeAlbum, api.MediaTypeSong, "foo"} {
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
	lenient := shared.EncodeOffsetCursor(20)
	for name, in := range map[string]api.BrowseQueryInput{
		"limit 0":      {Limit: ptr(0)},
		"limit 51":     {Limit: ptr(51)},
		"乱写的 cursor":   {Cursor: ptr("abc")},
		"宽松端点的 cursor": {Cursor: &lenient},
	} {
		in := in
		if _, err := h.QueryBrowseByType(adultCtx(), api.QueryBrowseByTypeRequestObject{MediaType: api.MediaTypeAv, Body: &in}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s 应 400, 实际 %v", name, err)
		}
	}
}

// 假下游: 七类各记下 ListByFilter 收到的条件, 回一页 2 张、总数 37; GetFilterCounts 回同一份计数
// (有完结状态的类型多给完结 / 连载的部数)。
var filterCountsFixture = &facetv1.FilterCounts{
	Tags: []*facetv1.TagIdCount{{TagId: 5, Count: 3}}, UntaggedCount: 1,
	Years: []*facetv1.YearCount{{Year: 2024, Count: 2}}, UnknownYearCount: 2,
}

var filterCountsWithCompletion = &facetv1.FilterCounts{
	Tags: []*facetv1.TagIdCount{{TagId: 5, Count: 3}}, UntaggedCount: 1,
	Years: []*facetv1.YearCount{{Year: 2024, Count: 2}}, UnknownYearCount: 2,
	CompletedCount: ptr(int32(2)), OngoingCount: ptr(int32(1)),
}

type fakeAnimeFilter struct {
	animev1connect.AnimeServiceClient
	*filterSpy
}

func (f fakeAnimeFilter) ListByFilter(_ context.Context, r *connect.Request[animev1.ListByFilterRequest]) (*connect.Response[animev1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	f.page, f.size = r.Msg.GetPage(), r.Msg.GetPageSize()
	return connect.NewResponse(&animev1.ListByFilterResponse{Page: &animev1.Page{Items: []*animev1.Anime{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeAnimeFilter) GetFilterCounts(context.Context, *connect.Request[animev1.GetFilterCountsRequest]) (*connect.Response[animev1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&animev1.GetFilterCountsResponse{Counts: filterCountsWithCompletion}), nil
}

type filterSpy struct {
	got        *facetv1.Filter
	page, size int32
}

type fakeMovieFilter struct {
	moviev1connect.MovieServiceClient
	*filterSpy
}

func (f fakeMovieFilter) ListByFilter(_ context.Context, r *connect.Request[moviev1.ListByFilterRequest]) (*connect.Response[moviev1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	f.page, f.size = r.Msg.GetPage(), r.Msg.GetPageSize()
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
	f.page, f.size = r.Msg.GetPage(), r.Msg.GetPageSize()
	return connect.NewResponse(&dramav1.ListByFilterResponse{Page: &dramav1.Page{Items: []*dramav1.Drama{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeDramaFilter) GetFilterCounts(context.Context, *connect.Request[dramav1.GetFilterCountsRequest]) (*connect.Response[dramav1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&dramav1.GetFilterCountsResponse{Counts: filterCountsWithCompletion}), nil
}

type fakeAVFilter struct {
	avv1connect.AVServiceClient
	*filterSpy
}

func (f fakeAVFilter) ListByFilter(_ context.Context, r *connect.Request[avv1.ListByFilterRequest]) (*connect.Response[avv1.ListByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	f.page, f.size = r.Msg.GetPage(), r.Msg.GetPageSize()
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
	f.page, f.size = r.Msg.GetPage(), r.Msg.GetPageSize()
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
	f.page, f.size = r.Msg.GetPage(), r.Msg.GetPageSize()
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
	f.page, f.size = r.Msg.GetPage(), r.Msg.GetPageSize()
	return connect.NewResponse(&clipv1.ListByFilterResponse{Page: &clipv1.Page{Items: []*clipv1.Clip{{Id: 1}, {Id: 2}}, Total: 37}}), nil
}
func (fakeClipFilter) GetFilterCounts(context.Context, *connect.Request[clipv1.GetFilterCountsRequest]) (*connect.Response[clipv1.GetFilterCountsResponse], error) {
	return connect.NewResponse(&clipv1.GetFilterCountsResponse{Counts: filterCountsFixture}), nil
}

type fakeTagNamesErr struct{ tagv1connect.TagServiceClient }

func (fakeTagNamesErr) ListByIDs(context.Context, *connect.Request[tagv1.ListByIDsRequest]) (*connect.Response[tagv1.ListByIDsResponse], error) {
	return nil, connect.NewError(connect.CodeUnavailable, nil)
}

// filterHandler 七类都接上假下游的 Handler (共用一个 spy)。
func filterHandler(spy *filterSpy) *Handler {
	return &Handler{media: &client.MediaClients{
		Anime: fakeAnimeFilter{filterSpy: spy},
		Movie: fakeMovieFilter{filterSpy: spy}, Drama: fakeDramaFilter{filterSpy: spy}, Av: fakeAVFilter{filterSpy: spy},
		UraAnime: fakeUraFilter{filterSpy: spy}, Threed: fakeThreedFilter{filterSpy: spy}, Clip: fakeClipFilter{filterSpy: spy},
		Tag: fakeTagNames{},
	}}
}

// 路由表: 七类各走自己的 ListByFilter / GetFilterCounts, 条件原样送下, total 是下游的总数。
func Test组合筛选_每类走自己的下游(t *testing.T) {
	spy := &filterSpy{}
	h := filterHandler(spy)
	for mt, c := range browseFilterCaps {
		spy.got = nil
		// 这一类的全部维度同时给 (每个一个值): 都要送到下游
		in := api.BrowseQueryInput{Limit: ptr(2)}
		fs := make([]api.BrowseFacetFilter, 0, len(c.facets))
		for i, f := range c.facets {
			fs = append(fs, api.BrowseFacetFilter{Field: f, Value: fmt.Sprintf("v%d", i)})
		}
		in.Facets = &fs
		resp, err := h.QueryBrowseByType(adultCtx(), api.QueryBrowseByTypeRequestObject{MediaType: mt, Body: &in})
		if err != nil {
			t.Fatalf("%s: %v", mt, err)
		}
		page := api.MediaCardPage(resp.(api.QueryBrowseByType200JSONResponse))
		if spy.got == nil || len(spy.got.GetFacets()) != len(c.facets) {
			t.Errorf("%s: 下游应收到 %d 个维度条件, 实际 %+v", mt, len(c.facets), spy.got)
		} else {
			for i, got := range spy.got.GetFacets() {
				dim, _ := filterFacetDim(mt, c.facets[i])
				if got.GetDim() != dim || got.GetValue() != fmt.Sprintf("v%d", i) {
					t.Errorf("%s: 第 %d 个维度应是 %v=v%d, 实际 %+v", mt, i, dim, i, got)
				}
			}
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
		if (o.Completion != nil) != c.completion {
			t.Errorf("%s: 完结状态项有无应与能力表一致 (%v), 实际 %+v", mt, c.completion, o.Completion)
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
