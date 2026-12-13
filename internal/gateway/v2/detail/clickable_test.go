package detail

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	"github.com/bukahou/geass/gen/media/clip/v1/clipv1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/browse"
)

// ===== 作品页上可点的维度都能带进组合筛选 =====
//
// 七类视频的详情里可点的字段 —— facets[].field、info[].facetField、credits[].facetField —— 都必须是这一类组合筛选
// (/browse/{mediaType}/query) 收的维度 (browse 的能力表, ⛔ 这里不另抄一份); tag 走 tagIds, 另算。
// 否则作品页上会有一个点了进组合筛选就 400 的维度。
// 装置: 每个字段都填上值 (filled), 让每一行、每个 chip、每个人都出出来; 多值列拆开的结果不影响字段。

// 七类各一个只给 GetByID (与同系列各卷) 的假下游, 作品的每个字段都有值。
type clickAnime struct {
	animev1connect.AnimeServiceClient
}

func (clickAnime) GetByID(context.Context, *connect.Request[animev1.GetByIDRequest]) (*connect.Response[animev1.GetByIDResponse], error) {
	return connect.NewResponse(&animev1.GetByIDResponse{Detail: &animev1.AnimeDetail{Anime: filled(&animev1.Anime{})}}), nil
}

type clickDrama struct {
	dramav1connect.DramaServiceClient
}

func (clickDrama) GetByID(context.Context, *connect.Request[dramav1.GetByIDRequest]) (*connect.Response[dramav1.GetByIDResponse], error) {
	return connect.NewResponse(&dramav1.GetByIDResponse{Detail: &dramav1.DramaDetail{Drama: filled(&dramav1.Drama{})}}), nil
}

type clickMovie struct {
	moviev1connect.MovieServiceClient
}

func (clickMovie) GetByID(context.Context, *connect.Request[moviev1.GetByIDRequest]) (*connect.Response[moviev1.GetByIDResponse], error) {
	return connect.NewResponse(&moviev1.GetByIDResponse{Detail: &moviev1.MovieDetail{Movie: filled(&moviev1.Movie{})}}), nil
}

type clickAV struct{ avv1connect.AVServiceClient }

func (clickAV) GetByID(context.Context, *connect.Request[avv1.GetByIDRequest]) (*connect.Response[avv1.GetByIDResponse], error) {
	return connect.NewResponse(&avv1.GetByIDResponse{Detail: &avv1.AVDetail{Av: filled(&avv1.AV{})}}), nil
}

type clickUra struct {
	uraanimev1connect.UraAnimeServiceClient
}

func (clickUra) GetByID(context.Context, *connect.Request[uraanimev1.GetByIDRequest]) (*connect.Response[uraanimev1.GetByIDResponse], error) {
	return connect.NewResponse(&uraanimev1.GetByIDResponse{Detail: &uraanimev1.UraAnimeDetail{UraAnime: filled(&uraanimev1.UraAnime{})}}), nil
}

func (clickUra) ListBySeries(context.Context, *connect.Request[uraanimev1.ListBySeriesRequest]) (*connect.Response[uraanimev1.ListBySeriesResponse], error) {
	return connect.NewResponse(&uraanimev1.ListBySeriesResponse{Page: &uraanimev1.Page{}}), nil
}

type clickThreed struct {
	threedv1connect.ThreedServiceClient
}

func (clickThreed) GetByID(context.Context, *connect.Request[threedv1.GetByIDRequest]) (*connect.Response[threedv1.GetByIDResponse], error) {
	return connect.NewResponse(&threedv1.GetByIDResponse{Detail: &threedv1.ThreedDetail{Threed: filled(&threedv1.Threed{})}}), nil
}

func (clickThreed) ListBySeries(context.Context, *connect.Request[threedv1.ListBySeriesRequest]) (*connect.Response[threedv1.ListBySeriesResponse], error) {
	return connect.NewResponse(&threedv1.ListBySeriesResponse{Page: &threedv1.Page{}}), nil
}

type clickClip struct {
	clipv1connect.ClipServiceClient
}

func (clickClip) GetByID(context.Context, *connect.Request[clipv1.GetByIDRequest]) (*connect.Response[clipv1.GetByIDResponse], error) {
	return connect.NewResponse(&clipv1.GetByIDResponse{Detail: &clipv1.ClipDetail{Clip: filled(&clipv1.Clip{})}}), nil
}

// clickableFields 一部作品详情里可点的全部字段 (按出现位置标注), 经与 GetMediaDetail 相同的出口过滤 (supportedFacets)。
func clickableFields(t *testing.T, h *Handler, mt api.MediaType) map[api.FacetField][]string {
	t.Helper()
	c, err := h.fetchCore(context.Background(), mt, 1)
	if err != nil {
		t.Fatalf("%s: %v", mt, err)
	}
	out := map[api.FacetField][]string{}
	for _, f := range supportedFacets(mt, c.facets) {
		out[f.Field] = append(out[f.Field], "facets")
	}
	for _, r := range c.profile.info {
		if r.FacetField != nil {
			out[*r.FacetField] = append(out[*r.FacetField], "info."+string(r.Key))
		}
	}
	for _, cr := range c.profile.credits {
		if cr.FacetField != nil {
			out[*cr.FacetField] = append(out[*cr.FacetField], "credits")
		}
	}
	return out
}

func Test作品页可点的维度都能带进组合筛选(t *testing.T) {
	h := &Handler{media: &client.MediaClients{
		Anime: clickAnime{}, Drama: clickDrama{}, Movie: clickMovie{}, Av: clickAV{},
		UraAnime: clickUra{}, Threed: clickThreed{}, Clip: clickClip{},
	}}
	types := []api.MediaType{api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeDrama, api.MediaTypeAv,
		api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip}
	total := 0
	for _, mt := range types {
		allowed, ok := browse.FilterFacetFields(mt)
		if !ok {
			t.Fatalf("%s 没有组合筛选 (能力表里没有这一类?)", mt)
		}
		for field, where := range clickableFields(t, h, mt) {
			total++
			if field == api.FacetFieldTag {
				continue // 题材走 tagIds
			}
			if !slices.Contains(allowed, field) {
				t.Errorf("%s 作品页上 %s 可点 (%v), 但组合筛选不收这个维度 (只收 %v)", mt, field, where, allowed)
			}
		}
	}
	// 阳性对照: 装置真的让可点的维度出来了 (七类合计远不止 0 个), 不是因为一个都没有才通过
	if total < len(types) {
		t.Fatalf("七类作品页一共只有 %d 个可点维度, 装置没填上", total)
	}
}

// ⭐ 短剧作品页不出出演: chip、资料行、演职员都没有 (阳性对照: 装置里出演有值)。
func Test短剧作品页不出出演(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Clip: clickClip{}}}
	c, err := h.fetchCore(context.Background(), api.MediaTypeClip, 1)
	if err != nil {
		t.Fatal(err)
	}
	if filled(&clipv1.Clip{}).GetActors() == "" {
		t.Fatal("装置里出演应有值")
	}
	for _, f := range c.facets {
		if f.Field == api.FacetFieldActor {
			t.Errorf("不该出出演 chip: %+v", f)
		}
	}
	for _, r := range c.profile.info {
		if r.Key == api.DetailInfoKeyActor || (r.FacetField != nil && *r.FacetField == api.FacetFieldActor) {
			t.Errorf("不该出出演资料行: %+v", r)
		}
	}
	if len(c.profile.credits) != 0 {
		t.Errorf("不该出演职员: %+v", c.profile.credits)
	}
}
