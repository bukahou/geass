package browse

import (
	"context"
	"fmt"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ListYearCounts GET /api/v2/browse/{mediaType}/years —— 各发行年份的作品数 (年份升序)。
//
// ⭐ 聚合在下游 (ListReleaseYearCounts), 网关只按类型路由与翻译形状。
// 只有 anime / movie / drama; 其余 400。门禁先于类型判断, 与其它 {mediaType} 端点同一个顺序。
func (h *Handler) ListYearCounts(ctx context.Context, req api.ListYearCountsRequestObject) (api.ListYearCountsResponseObject, error) {
	mt := req.MediaType
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	m := h.media
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &animev1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return api.ListYearCounts200JSONResponse{Items: yearCountsOf(r.Msg.GetItems())}, nil
	case api.MediaTypeMovie:
		r, err := m.Movie.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &moviev1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return api.ListYearCounts200JSONResponse{Items: yearCountsOf(r.Msg.GetItems())}, nil
	case api.MediaTypeDrama:
		r, err := m.Drama.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &dramav1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return api.ListYearCounts200JSONResponse{Items: yearCountsOf(r.Msg.GetItems())}, nil
	}
	return nil, shared.BadRequest(fmt.Sprintf("%s 不支持按年份统计 (目前只有 anime / movie / drama)", mt))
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

// 契约: top-facets 的 limit 缺省 8, 最大 24 (超过按 24, 不报错)。
const (
	topFacetsDefault = 8
	topFacetsMax     = 24
)

// ListTopFacetValues GET /api/v2/browse/{mediaType}/top-facets?field= —— 作品最多的几个工作室 / 导演 (带配图)。
//
// ⭐ 支持的组合只有下面两个分支 (anime + studio、movie + director), 其余 400。
// 每个组合也必须是 by-facet 支持的 (图块点进去要能跳) —— stats_test 逐个核对 shared.FacetSupported。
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
	return nil, shared.BadRequest(fmt.Sprintf("不支持的排名维度: %s 没有 %s (目前只有 anime 的 studio、movie 的 director)", mt, field))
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
