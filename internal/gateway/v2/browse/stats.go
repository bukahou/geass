package browse

import (
	"context"
	"fmt"
	"math"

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

// fetchYearCounts 各发行年份的作品数 (年份升序) —— 静态路由表, 每个类型一条固定的 ListReleaseYearCounts;
// 不支持的类型 400。片库目录的两张年份柱图 (library_years.go) 用它。⛔ 不在这里判门禁 (调用方先判)。
func (h *Handler) fetchYearCounts(ctx context.Context, mt api.MediaType) ([]releaseYearCount, error) {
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

// releaseYearCount 某一发行年份的作品数 —— 年份柱图 (library_years.go) 的原料, 不直接出现在响应里。
type releaseYearCount struct {
	Year  int
	Count int
}

// yearCount 是三个下游各自的 YearCount 共有的读法 (同结构、不同 Go 类型)。
type yearCount interface {
	GetYear() int32
	GetCount() int32
}

func yearCountsOf[T yearCount](items []T) []releaseYearCount {
	out := make([]releaseYearCount, 0, len(items))
	for _, x := range items {
		out = append(out, releaseYearCount{Year: int(x.GetYear()), Count: int(x.GetCount())})
	}
	return out
}

// 契约: top-facets 的 limit 缺省 8, 最大 200 (超过按 200, 不报错); 更多的取值按 cursor 翻页 (目录视图要全部)。
const (
	topFacetsDefault = 8
	topFacetsMax     = 200
)

// ListTopFacetValues GET /api/v2/browse/{mediaType}/top-facets?field= —— 作品最多的几个工作室 / 导演 (带配图)。
//
// ⭐ 支持的组合: anime + studio, 以及 privateFacetDims / publicFacetDims 表里的组合 (topFacetDim); 其余 400。
// 每个组合也必须是 by-facet 支持的 (图块点进去要能跳) —— 测试逐个核对 shared.FacetSupported。
// 计数、挑图、系列的前三卷与年份跨度都在下游 (ListFacetStats), 规则见 media/shared.AggregateFacetStats;
// anime 的工作室按 LIKE 包含计 (与 by-facet 的 ListByStudio 同口径)。
// ⭐ 各类型的下游用同一份匹配规则做计数与 ListBy<维度> —— 图块上的数字等于点进去的总数。
func (h *Handler) ListTopFacetValues(ctx context.Context, req api.ListTopFacetValuesRequestObject) (api.ListTopFacetValuesResponseObject, error) {
	mt, field := req.MediaType, req.Params.Field
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	voiceType, err := topFacetVoiceType(mt, field, req.Params.VoiceType)
	if err != nil {
		return nil, err
	}
	limit := int(shared.ClampLimit(req.Params.Limit, topFacetsDefault, topFacetsMax))
	offset := 0
	if req.Params.Cursor != nil {
		offset = shared.DecodeOffsetCursor(*req.Params.Cursor)
	}
	// ⭐ 翻页: 下游按 (count DESC, value ASC) 全序给前 N 个 —— 取到这一页末尾再多一个, 多出来的那个说明还有下一页。
	// 下游本来就把全部作品读进内存再聚合 (limit 只是截断), 所以不必为 offset 改五个下游的契约。
	items, err := h.facetValues(ctx, mt, field, int32(offset+limit+1), voiceType)
	if err != nil {
		return nil, err
	}
	page, next := pageOfFacetValues(items, offset, limit)
	return api.ListTopFacetValues200JSONResponse{Items: page, NextCursor: shared.OptStr(next)}, nil
}

// facetValues 某一类某个维度的取值, 按排名顺序 (count DESC, value ASC) 取前 fetch 个。
// ⭐ top-facets 的每一页与筛选项的取值个数 (facetValueCount) 都经这里 —— 同一个下游调用, 列表与个数是同一个事实。
// 不支持的组合 400。
func (h *Handler) facetValues(ctx context.Context, mt api.MediaType, field api.FacetField, fetch int32, voiceType string) ([]api.FacetValueCount, error) {
	if mt == api.MediaTypeAnime && field == api.FacetFieldStudio {
		r, err := h.media.Anime.ListTopStudios(ctx, client.NewMediaRequest(ctx, &animev1.ListTopStudiosRequest{Limit: fetch}))
		if err != nil {
			return nil, err
		}
		return facetValueCountsOf(r.Msg.GetItems(), (*animev1.StudioCount).GetStudio), nil
	}
	dim, ok := topFacetDim(mt, field)
	if !ok {
		return nil, shared.BadRequest(fmt.Sprintf("不支持的排名维度: %s 没有 %s", mt, field))
	}
	stats, err := h.listFacetStats(ctx, mt, dim, "", fetch, voiceType)
	if err != nil {
		return nil, err
	}
	items := make([]api.FacetValueCount, 0, len(stats))
	for _, s := range stats {
		items = append(items, facetValueCountOf(s))
	}
	return items, nil
}

// allFacetValues 要全部取值时给下游的条数。下游的 ListFacetStats 把 <=0 当全部, 而 anime 的 ListTopStudios
// 把 <=0 当 8 —— 两边统一给上限值, 都是「全部」。
const allFacetValues = math.MaxInt32

// facetValueCount 某一类某个维度一共有几个取值 = top-facets 按 nextCursor 一页页取完的条数 (不分 voiceType)。
// 取的是与 top-facets 同一个下游调用的全部取值再数条数, ⛔ 不另写一套计数。
func (h *Handler) facetValueCount(ctx context.Context, mt api.MediaType, field api.FacetField) (int, error) {
	items, err := h.facetValues(ctx, mt, field, allFacetValues, "")
	if err != nil {
		return 0, err
	}
	return len(items), nil
}

// topFacetVoiceType 排名的 voiceType 参数: 只有 voice + author 认 (计数只算这一类), 不传 = 空串 = 全部。
// ⛔ 其余组合带了 → 400, 不当作没带: 那样返回的是不分类的计数, 客户端看不出筛选没生效 (与 by-facet 的 tag / albumGroup 同一约定)。
func topFacetVoiceType(mt api.MediaType, field api.FacetField, vt *api.VoiceType) (string, error) {
	if vt == nil {
		return "", nil
	}
	if mt != api.MediaTypeVoice || field != api.FacetFieldAuthor {
		return "", shared.BadRequest("voiceType 只支持 mediaType=voice 且 field=author")
	}
	return string(*vt), nil
}

// pageOfFacetValues 从下游给的前 offset+limit+1 个里切出这一页; 还有剩余时给下一页的游标。
func pageOfFacetValues(items []api.FacetValueCount, offset, limit int) ([]api.FacetValueCount, string) {
	if offset >= len(items) {
		return []api.FacetValueCount{}, ""
	}
	end := offset + limit
	if end >= len(items) {
		return items[offset:], ""
	}
	return items[offset:end], shared.EncodeOffsetCursor(end)
}

// facetValueCount 是下游 StudioCount 的读法。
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
