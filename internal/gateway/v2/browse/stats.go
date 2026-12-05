package browse

import (
	"context"
	"fmt"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ListYearCounts GET /api/v2/browse/{mediaType}/years —— 各发行年份的作品数 (年份升序)。
//
// ⭐ 聚合在下游 (ListReleaseYearCounts), 网关只按类型路由与翻译形状。
// anime / movie / drama / av / uraanime / threed; 其余 400 (clip 发行日不可靠、voice 没有发行日)。
// 门禁先于类型判断, 与其它 {mediaType} 端点同一个顺序。
func (h *Handler) ListYearCounts(ctx context.Context, req api.ListYearCountsRequestObject) (api.ListYearCountsResponseObject, error) {
	mt := req.MediaType
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	items, err := h.fetchYearCounts(ctx, mt)
	if err != nil {
		return nil, err
	}
	return api.ListYearCounts200JSONResponse{Items: items}, nil
}

// fetchYearCounts 各发行年份的作品数 (年份升序) —— 静态路由表, 每个类型一条固定的 ListReleaseYearCounts;
// 不支持的类型 400。/years 与片库目录的两张年份柱图 (library_years.go) 共用。⛔ 不在这里判门禁 (调用方先判)。
func (h *Handler) fetchYearCounts(ctx context.Context, mt api.MediaType) ([]api.YearCount, error) {
	m := h.media
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &animev1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeMovie:
		r, err := m.Movie.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &moviev1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeDrama:
		r, err := m.Drama.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &dramav1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeAv:
		r, err := m.Av.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &avv1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeThreed:
		r, err := m.Threed.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &threedv1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	}
	return nil, shared.BadRequest(fmt.Sprintf("%s 不支持按年份统计 (目前只有 anime / movie / drama / av / uraanime / threed)", mt))
}

// yearCount 是三个下游各自的 YearCount 共有的读法 (同结构、不同 Go 类型)。
type yearCount interface {
	GetYear() int32
	GetCount() int32
}

func yearCountsOf[T yearCount](items []T) []api.YearCount {
	out := make([]api.YearCount, 0, len(items))
	for _, x := range items {
		out = append(out, api.YearCount{Year: int(x.GetYear()), Count: int(x.GetCount())})
	}
	return out
}

// 契约: top-facets 的 limit 缺省 8, 最大 200 (超过按 200, 不报错)。
// 200 是目录视图的全量 (devdb: 主演 111、系列 192、厂牌 72); 下游各表都在千行以内, 一次全给不翻页。
const (
	topFacetsDefault = 8
	topFacetsMax     = 200
)

// ListTopFacetValues GET /api/v2/browse/{mediaType}/top-facets?field= —— 作品最多的几个工作室 / 导演 (带配图)。
//
// ⭐ 支持的组合: anime + studio、movie + director, 以及私密类型 privateFacetDims 表里的组合; 其余 400。
// 每个组合也必须是 by-facet 支持的 (图块点进去要能跳) —— 测试逐个核对 shared.FacetSupported。
// 私密类型的计数、挑图、系列的前三卷与年份跨度都在下游 (ListFacetStats), 规则见 media/shared.AggregateFacetStats。
// ⭐ 计数与挑图都在下游: anime 的工作室按 LIKE 包含计 (与 by-facet 的 ListByStudio 同口径),
// movie 的导演按逗号多值每位各算一次 (与 by-facet 的 FIND_IN_SET 同口径) —— 图块上的数字等于点进去的总数。
func (h *Handler) ListTopFacetValues(ctx context.Context, req api.ListTopFacetValuesRequestObject) (api.ListTopFacetValuesResponseObject, error) {
	mt, field := req.MediaType, req.Params.Field
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	limit := shared.ClampLimit(req.Params.Limit, topFacetsDefault, topFacetsMax)
	m := h.media
	switch {
	case mt == api.MediaTypeAnime && field == api.FacetFieldStudio:
		r, err := m.Anime.ListTopStudios(ctx, client.NewMediaRequest(ctx, &animev1.ListTopStudiosRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		return api.ListTopFacetValues200JSONResponse{Items: facetValueCountsOf(r.Msg.GetItems(), (*animev1.StudioCount).GetStudio)}, nil
	case mt == api.MediaTypeMovie && field == api.FacetFieldDirector:
		r, err := m.Movie.ListTopDirectors(ctx, client.NewMediaRequest(ctx, &moviev1.ListTopDirectorsRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		return api.ListTopFacetValues200JSONResponse{Items: facetValueCountsOf(r.Msg.GetItems(), (*moviev1.DirectorCount).GetDirector)}, nil
	}
	if dim, ok := privateFacetDim(mt, field); ok {
		stats, err := h.listFacetStats(ctx, mt, dim, "", limit)
		if err != nil {
			return nil, err
		}
		items := make([]api.FacetValueCount, 0, len(stats))
		for _, s := range stats {
			items = append(items, facetValueCountOf(s))
		}
		return api.ListTopFacetValues200JSONResponse{Items: items}, nil
	}
	return nil, shared.BadRequest(fmt.Sprintf("不支持的排名维度: %s 没有 %s", mt, field))
}

// facetValueCount 是下游 StudioCount / DirectorCount 共有的读法。
type facetValueCount interface {
	GetCount() int32
	GetImageUrl() string
}

func facetValueCountsOf[T facetValueCount](items []T, value func(T) string) []api.FacetValueCount {
	out := make([]api.FacetValueCount, 0, len(items))
	for _, x := range items {
		out = append(out, api.FacetValueCount{Value: value(x), Count: int(x.GetCount()), ImageUrl: shared.OptStr(x.GetImageUrl())})
	}
	return out
}
