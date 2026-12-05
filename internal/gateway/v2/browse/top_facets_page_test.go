package browse

import (
	"context"
	"fmt"
	"testing"

	"connectrpc.com/connect"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// manySeriesUraanime 的 ListFacetStats 有 total 个系列 (s000, s001, …, 已是全序), 按 limit 截断。
type manySeriesUraanime struct {
	uraanimev1connect.UraAnimeServiceClient
	total int
}

func (f manySeriesUraanime) ListFacetStats(_ context.Context, r *connect.Request[uraanimev1.ListFacetStatsRequest]) (*connect.Response[uraanimev1.ListFacetStatsResponse], error) {
	n := f.total
	if l := int(r.Msg.GetLimit()); l > 0 && l < n {
		n = l
	}
	items := make([]*facetv1.FacetStat, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, &facetv1.FacetStat{Value: fmt.Sprintf("s%03d", i), Count: 1})
	}
	return connect.NewResponse(&uraanimev1.ListFacetStatsResponse{Items: items}), nil
}

// ⭐ 系列多于一页上限 (200) 时: 按 nextCursor 一页页取能取全, 不重不漏; 最后一页不带 nextCursor。
// 阳性对照: 不带 cursor 的老调用照旧拿前 limit 个 (只是多了 nextCursor 字段)。
func Test排名维度_游标翻页取全(t *testing.T) {
	h := &Handler{media: &client.MediaClients{UraAnime: manySeriesUraanime{total: 250}}}
	limit := 200
	var (
		got    []string
		cursor *string
		pages  int
	)
	for {
		resp, err := h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{MediaType: api.MediaTypeUraanime,
			Params: api.ListTopFacetValuesParams{Field: api.FacetFieldSeries, Limit: &limit, Cursor: cursor}})
		if err != nil {
			t.Fatal(err)
		}
		page := resp.(api.ListTopFacetValues200JSONResponse)
		for _, x := range page.Items {
			got = append(got, x.Value)
		}
		pages++
		if page.NextCursor == nil {
			break
		}
		if pages > 5 {
			t.Fatal("翻页停不下来")
		}
		cursor = page.NextCursor
	}
	if pages != 2 || len(got) != 250 || got[0] != "s000" || got[200] != "s200" || got[249] != "s249" {
		t.Fatalf("应分 2 页取全 250 个且顺序不变, 实际 %d 页 %d 个 (首 %v)", pages, len(got), got[:1])
	}

	eight := 8
	resp, err := h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{MediaType: api.MediaTypeUraanime,
		Params: api.ListTopFacetValuesParams{Field: api.FacetFieldSeries, Limit: &eight}})
	if err != nil {
		t.Fatal(err)
	}
	if p := resp.(api.ListTopFacetValues200JSONResponse); len(p.Items) != 8 || p.Items[7].Value != "s007" || p.NextCursor == nil {
		t.Fatalf("不带 cursor 应拿前 8 个并带 nextCursor, 实际 %d 个", len(p.Items))
	}

	// 正好取完 (不多不少) 时不给 nextCursor
	h = &Handler{media: &client.MediaClients{UraAnime: manySeriesUraanime{total: 200}}}
	resp, err = h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{MediaType: api.MediaTypeUraanime,
		Params: api.ListTopFacetValuesParams{Field: api.FacetFieldSeries, Limit: &limit}})
	if err != nil {
		t.Fatal(err)
	}
	if p := resp.(api.ListTopFacetValues200JSONResponse); len(p.Items) != 200 || p.NextCursor != nil {
		t.Fatalf("正好 200 个应一页取完且不带 nextCursor, 实际 %d 个 next=%v", len(p.Items), p.NextCursor)
	}
}
