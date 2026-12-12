package detail

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

type fakeAvDetailClient struct {
	avv1connect.AVServiceClient
	detail *avv1.AVDetail
}

func (f fakeAvDetailClient) GetByID(context.Context, *connect.Request[avv1.GetByIDRequest]) (*connect.Response[avv1.GetByIDResponse], error) {
	return connect.NewResponse(&avv1.GetByIDResponse{Detail: f.detail}), nil
}

// ⭐ av / uraanime 的品牌可点: 详情 facets 带 field=label 的 chip, 名字取叫法表 (「品牌」),
// value 是库里的原串 (by-facet 的 label 按整串精确匹配、区分大小写, ⛔ 不能改写)。
func Test详情_品牌chip(t *testing.T) {
	for _, c := range []struct {
		mt    api.MediaType
		h     *Handler
		label string
	}{
		{api.MediaTypeAv, &Handler{media: &client.MediaClients{Av: fakeAvDetailClient{detail: &avv1.AVDetail{
			Av: &avv1.AV{Id: 1, Code: "X-1", Maker: "S1", Label: "SODstar"}}}}}, "SODstar"},
		{api.MediaTypeUraanime, &Handler{media: &client.MediaClients{UraAnime: fakeUraAnimeClient{detail: &uraanimev1.UraAnimeDetail{
			UraAnime: &uraanimev1.UraAnime{Id: 2, Maker: "M", Label: "Queen Bee（メディアバンク）"}}}}}, "Queen Bee（メディアバンク）"},
	} {
		core, err := c.h.fetchCore(context.Background(), c.mt, 1)
		if err != nil {
			t.Fatal(err)
		}
		var got *api.DetailFacet
		for _, f := range supportedFacets(c.mt, core.facets) {
			if f.Field == api.FacetFieldLabel {
				got = &f
			}
		}
		if got == nil || got.Value != c.label || got.Label != "品牌" {
			t.Errorf("%s: 应有品牌 chip (value %q, 名字 品牌), 实际 %+v", c.mt, c.label, got)
		}
	}
	// 没有品牌的不出 chip
	h := &Handler{media: &client.MediaClients{UraAnime: fakeUraAnimeClient{detail: &uraanimev1.UraAnimeDetail{UraAnime: &uraanimev1.UraAnime{Id: 3, Maker: "M"}}}}}
	core, err := h.fetchCore(context.Background(), api.MediaTypeUraanime, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range core.facets {
		if f.Field == api.FacetFieldLabel {
			t.Errorf("没有品牌不该出 chip, 实际 %+v", f)
		}
	}
}
