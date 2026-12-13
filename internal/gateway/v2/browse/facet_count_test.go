package browse

import (
	"context"
	"fmt"
	"testing"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ===== 假下游的取值统计 (挂在 filter_test 的七个假下游上) =====
//
// 忠实于真下游的截断约定 (测试替身要与真的一致, 否则测不出传错 limit):
//   - ListFacetStats: limit <= 0 = 全部, 否则前 limit 个;
//   - anime ListTopStudios: limit <= 0 按 8 个。
// 每个 (类型, 维度) 的取值个数不同, 其中 av 主演多于 top-facets 一页的上限 (200), 要翻页才取得完。

func fakeValueTotal(mt api.MediaType, dim facetv1.Dim) int {
	if mt == api.MediaTypeAv && dim == facetv1.Dim_DIM_ACTRESS {
		return 257
	}
	return 3 + (len(mt)*13+int(dim)*7)%50
}

func fakeFacetStats(mt api.MediaType, dim facetv1.Dim, limit int32) []*facetv1.FacetStat {
	n := fakeValueTotal(mt, dim)
	if limit > 0 && int(limit) < n {
		n = int(limit)
	}
	out := make([]*facetv1.FacetStat, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, &facetv1.FacetStat{Value: fmt.Sprintf("%s-%d-%03d", mt, dim, i), Count: int32(1000 - i)})
	}
	return out
}

func (fakeAnimeFilter) ListTopStudios(_ context.Context, r *connect.Request[animev1.ListTopStudiosRequest]) (*connect.Response[animev1.ListTopStudiosResponse], error) {
	limit := r.Msg.GetLimit()
	if limit <= 0 {
		limit = 8
	}
	stats := fakeFacetStats(api.MediaTypeAnime, facetv1.Dim_DIM_STUDIO, limit)
	items := make([]*animev1.StudioCount, 0, len(stats))
	for _, s := range stats {
		items = append(items, &animev1.StudioCount{Studio: s.GetValue(), Count: s.GetCount()})
	}
	return connect.NewResponse(&animev1.ListTopStudiosResponse{Items: items}), nil
}

func (fakeMovieFilter) ListFacetStats(_ context.Context, r *connect.Request[moviev1.ListFacetStatsRequest]) (*connect.Response[moviev1.ListFacetStatsResponse], error) {
	return connect.NewResponse(&moviev1.ListFacetStatsResponse{Items: fakeFacetStats(api.MediaTypeMovie, r.Msg.GetDim(), r.Msg.GetLimit())}), nil
}

func (fakeDramaFilter) ListFacetStats(_ context.Context, r *connect.Request[dramav1.ListFacetStatsRequest]) (*connect.Response[dramav1.ListFacetStatsResponse], error) {
	return connect.NewResponse(&dramav1.ListFacetStatsResponse{Items: fakeFacetStats(api.MediaTypeDrama, r.Msg.GetDim(), r.Msg.GetLimit())}), nil
}

func (fakeAVFilter) ListFacetStats(_ context.Context, r *connect.Request[avv1.ListFacetStatsRequest]) (*connect.Response[avv1.ListFacetStatsResponse], error) {
	return connect.NewResponse(&avv1.ListFacetStatsResponse{Items: fakeFacetStats(api.MediaTypeAv, r.Msg.GetDim(), r.Msg.GetLimit())}), nil
}

func (fakeUraFilter) ListFacetStats(_ context.Context, r *connect.Request[uraanimev1.ListFacetStatsRequest]) (*connect.Response[uraanimev1.ListFacetStatsResponse], error) {
	return connect.NewResponse(&uraanimev1.ListFacetStatsResponse{Items: fakeFacetStats(api.MediaTypeUraanime, r.Msg.GetDim(), r.Msg.GetLimit())}), nil
}

func (fakeThreedFilter) ListFacetStats(_ context.Context, r *connect.Request[threedv1.ListFacetStatsRequest]) (*connect.Response[threedv1.ListFacetStatsResponse], error) {
	return connect.NewResponse(&threedv1.ListFacetStatsResponse{Items: fakeFacetStats(api.MediaTypeThreed, r.Msg.GetDim(), r.Msg.GetLimit())}), nil
}

func (fakeClipFilter) ListFacetStats(_ context.Context, r *connect.Request[clipv1.ListFacetStatsRequest]) (*connect.Response[clipv1.ListFacetStatsResponse], error) {
	return connect.NewResponse(&clipv1.ListFacetStatsResponse{Items: fakeFacetStats(api.MediaTypeClip, r.Msg.GetDim(), r.Msg.GetLimit())}), nil
}

// topFacetsAll 按 nextCursor 把 top-facets 一页页取完 (每页 limit 个), 返回全部取值。
func topFacetsAll(t *testing.T, h *Handler, mt api.MediaType, f api.FacetField, limit int) []string {
	t.Helper()
	var (
		got    []string
		cursor *string
	)
	for pages := 0; ; pages++ {
		if pages > 20 {
			t.Fatalf("%s/%s: 翻页停不下来", mt, f)
		}
		resp, err := h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{MediaType: mt,
			Params: api.ListTopFacetValuesParams{Field: f, Limit: &limit, Cursor: cursor}})
		if err != nil {
			t.Fatalf("%s/%s top-facets: %v", mt, f, err)
		}
		page := resp.(api.ListTopFacetValues200JSONResponse)
		for _, x := range page.Items {
			got = append(got, x.Value)
		}
		if page.NextCursor == nil {
			return got
		}
		cursor = page.NextCursor
	}
}

// ⭐ 筛选项里每个维度的取值个数 = 把 top-facets (同一类、同一 field) 按 nextCursor 取完的条数 —— 目录页标题与列表一致。
// 逐个核对能力表里的全部 (类型, 维度); 每个组合的取值个数不同 (防串), av 主演要翻两页。
// 阳性对照: 个数等于假下游的总数 (不是两边都取成 0 或都只取到一页)。
func Test筛选项_维度取值个数等于目录条数(t *testing.T) {
	h := filterHandler(&filterSpy{})
	checked := 0
	for mt, c := range browseFilterCaps {
		opt, err := h.GetBrowseFilterOptions(adultCtx(), api.GetBrowseFilterOptionsRequestObject{MediaType: mt})
		if err != nil {
			t.Fatalf("%s filter-options: %v", mt, err)
		}
		o := api.BrowseFilterOptions(opt.(api.GetBrowseFilterOptions200JSONResponse))
		if len(o.Facets) != len(c.facets) {
			t.Fatalf("%s: 维度数应 %d, 实际 %d", mt, len(c.facets), len(o.Facets))
		}
		for _, fo := range o.Facets {
			all := topFacetsAll(t, h, mt, fo.Field, 200)
			dim := facetv1.Dim_DIM_STUDIO
			if mt != api.MediaTypeAnime {
				dim, _ = topFacetDim(mt, fo.Field)
			}
			if fo.ValueCount != len(all) || fo.ValueCount != fakeValueTotal(mt, dim) {
				t.Errorf("%s/%s: 取值个数 %d, top-facets 取完 %d 条, 下游共 %d 个 —— 应三者相等", mt, fo.Field, fo.ValueCount, len(all), fakeValueTotal(mt, dim))
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("一个维度都没核对到")
	}
}

// 量词: 与叫法表同一出处, 能力表里每个维度都有; 按维度的叫法给 (主演 / 导演 / 出演 = 位, 厂牌 / 制作 / 工作室 = 家,
// 品牌 / 社团 / 系列 / 国家/地区 = 个)。
func Test筛选项_维度量词(t *testing.T) {
	byLabel := map[string]string{
		"主演": "位", "导演": "位", "出演": "位",
		"厂牌": "家", "制作": "家", "工作室": "家",
		"品牌": "个", "社团": "个", "系列": "个", "国家/地区": "个",
	}
	h := filterHandler(&filterSpy{})
	for mt := range browseFilterCaps {
		opt, err := h.GetBrowseFilterOptions(adultCtx(), api.GetBrowseFilterOptionsRequestObject{MediaType: mt})
		if err != nil {
			t.Fatalf("%s filter-options: %v", mt, err)
		}
		for _, fo := range api.BrowseFilterOptions(opt.(api.GetBrowseFilterOptions200JSONResponse)).Facets {
			want, ok := byLabel[fo.Label]
			if !ok {
				t.Errorf("%s/%s: 叫法 %q 不在量词清单里 (新维度先定量词)", mt, fo.Field, fo.Label)
				continue
			}
			if fo.MeasureWord != want || shared.FacetMeasureWord(mt, fo.Field) != want {
				t.Errorf("%s/%s (%s): 量词应 %q, 实际 %q", mt, fo.Field, fo.Label, want, fo.MeasureWord)
			}
		}
	}
}

// 任何一个维度的取值个数取不到 → 整个 filter-options 报错 (⛔ 不给缺了个数的筛选项, 也不当成 0)。
func Test筛选项_取值个数取不到时报错(t *testing.T) {
	h := filterHandler(&filterSpy{})
	h.media.Av = failingFacetAV{fakeAVFilter{filterSpy: &filterSpy{}}}
	if _, err := h.GetBrowseFilterOptions(adultCtx(), api.GetBrowseFilterOptionsRequestObject{MediaType: api.MediaTypeAv}); err == nil {
		t.Fatal("下游取值统计出错时应报错")
	}
}

type failingFacetAV struct{ fakeAVFilter }

func (failingFacetAV) ListFacetStats(context.Context, *connect.Request[avv1.ListFacetStatsRequest]) (*connect.Response[avv1.ListFacetStatsResponse], error) {
	return nil, connect.NewError(connect.CodeUnavailable, nil)
}
