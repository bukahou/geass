package browse

import (
	"context"
	"fmt"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// privateFacetDims 私密类型的 (类型, 维度) → 下游的统计维度。
//
// ⭐ 排名带配图 (top-facets) 与维度页说明 (facet-summary) 都查这一张表; 表里每个组合也必须是
// by-facet 支持的 (图块 / 说明点进去要能跳) —— facetstats_test 逐个核对 shared.FacetSupported。
// 下游各类型的服务各自再判一次 (不支持的维度回 InvalidArgument), 这里先挡掉, 少一次往返。
//
//mediatype:except anime drama movie album song -- 公开类型在 publicFacetDims
var privateFacetDims = map[api.MediaType]map[api.FacetField]facetv1.Dim{
	api.MediaTypeAv: {
		api.FacetFieldActress: facetv1.Dim_DIM_ACTRESS,
		api.FacetFieldMaker:   facetv1.Dim_DIM_MAKER,
		api.FacetFieldSeries:  facetv1.Dim_DIM_SERIES,
		api.FacetFieldLabel:   facetv1.Dim_DIM_LABEL,
	},
	api.MediaTypeUraanime: {
		api.FacetFieldSeries: facetv1.Dim_DIM_SERIES,
		api.FacetFieldMaker:  facetv1.Dim_DIM_MAKER,
		api.FacetFieldLabel:  facetv1.Dim_DIM_LABEL,
	},
	api.MediaTypeThreed: {
		api.FacetFieldStudio: facetv1.Dim_DIM_STUDIO,
		api.FacetFieldSeries: facetv1.Dim_DIM_SERIES,
	},
	api.MediaTypeClip: {
		api.FacetFieldActor: facetv1.Dim_DIM_ACTOR,
	},
	api.MediaTypeVoice: {
		api.FacetFieldAuthor: facetv1.Dim_DIM_AUTHOR,
		api.FacetFieldSeries: facetv1.Dim_DIM_SERIES,
	},
}

// privateFacetDim 查表; 表外的组合 ok=false。
func privateFacetDim(mt api.MediaType, f api.FacetField) (facetv1.Dim, bool) {
	d, ok := privateFacetDims[mt][f]
	return d, ok
}

// publicFacetDims 公开类型里走 ListFacetStats 的排名维度 (anime + studio 另走 ListTopStudios)。
//
// ⭐ 只给排名 (top-facets) 用, 维度页说明 (facet-summary) 不查它 —— 说明只有私密类型有。
// 表里每个组合也必须是 by-facet 支持的 (facet_support_test 逐个核对)。
//
//mediatype:except anime album song av ura_anime threed clip voice -- anime 的工作室走 ListTopStudios, 音乐没有维度统计, 私密类型在 privateFacetDims
var publicFacetDims = map[api.MediaType]map[api.FacetField]facetv1.Dim{
	api.MediaTypeMovie: {
		api.FacetFieldDirector: facetv1.Dim_DIM_DIRECTOR,
		api.FacetFieldActor:    facetv1.Dim_DIM_ACTOR,
		api.FacetFieldCountry:  facetv1.Dim_DIM_COUNTRY,
	},
	api.MediaTypeDrama: {
		api.FacetFieldCountry: facetv1.Dim_DIM_COUNTRY,
	},
}

// topFacetDim 排名维度: 私密类型查 privateFacetDims, 公开类型查 publicFacetDims; 表外的组合 ok=false。
func topFacetDim(mt api.MediaType, f api.FacetField) (facetv1.Dim, bool) {
	if d, ok := privateFacetDim(mt, f); ok {
		return d, true
	}
	d, ok := publicFacetDims[mt][f]
	return d, ok
}

// listFacetStats 某一类某个维度的取值统计 (私密类型与 movie / drama) —— 静态路由表, 每个类型一条固定的 ListFacetStats。
// keyword 非空时下游只留取值包含它的; limit <= 0 = 全部。
// voiceType 只有 voice 用 (只数这一类的作品), 其余类型的调用方传空串。order 是下游的顺序 (定义在 facet.v1.FacetOrder)。
func (h *Handler) listFacetStats(ctx context.Context, mt api.MediaType, dim facetv1.Dim, keyword string, limit int32, voiceType string, order facetv1.FacetOrder) ([]*facetv1.FacetStat, error) {
	m := h.media
	//mediatype:except anime album song -- anime 的工作室走 ListTopStudios, 音乐没有维度统计
	switch mt {
	case api.MediaTypeMovie:
		r, err := m.Movie.ListFacetStats(ctx, client.NewMediaRequest(ctx, &moviev1.ListFacetStatsRequest{Dim: dim, Limit: limit, Keyword: keyword, Order: order}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetItems(), nil
	case api.MediaTypeDrama:
		r, err := m.Drama.ListFacetStats(ctx, client.NewMediaRequest(ctx, &dramav1.ListFacetStatsRequest{Dim: dim, Limit: limit, Keyword: keyword, Order: order}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetItems(), nil
	case api.MediaTypeAv:
		r, err := m.Av.ListFacetStats(ctx, client.NewMediaRequest(ctx, &avv1.ListFacetStatsRequest{Dim: dim, Limit: limit, Keyword: keyword, Order: order}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetItems(), nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.ListFacetStats(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListFacetStatsRequest{Dim: dim, Limit: limit, Keyword: keyword, Order: order}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetItems(), nil
	case api.MediaTypeThreed:
		r, err := m.Threed.ListFacetStats(ctx, client.NewMediaRequest(ctx, &threedv1.ListFacetStatsRequest{Dim: dim, Limit: limit, Keyword: keyword, Order: order}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetItems(), nil
	case api.MediaTypeClip:
		r, err := m.Clip.ListFacetStats(ctx, client.NewMediaRequest(ctx, &clipv1.ListFacetStatsRequest{Dim: dim, Limit: limit, Keyword: keyword, Order: order}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetItems(), nil
	case api.MediaTypeVoice:
		r, err := m.Voice.ListFacetStats(ctx, client.NewMediaRequest(ctx, &voicev1.ListFacetStatsRequest{Dim: dim, Limit: limit, Keyword: keyword, VoiceType: voiceType, Order: order}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetItems(), nil
	}
	return nil, shared.BadRequest(fmt.Sprintf("%s 没有维度统计", mt))
}

// fetchFacetSummary 私密类型某个维度取值的说明 —— 静态路由表, 每个类型一条固定的 GetFacetSummary。
// tagIDs 只有题材维度 (DIM_TAG) 用, 其余维度为空。
func (h *Handler) fetchFacetSummary(ctx context.Context, mt api.MediaType, dim facetv1.Dim, value string, tagIDs []int64) (*facetv1.FacetSummary, error) {
	m := h.media
	//mediatype:except anime drama movie album song -- 维度页说明只有私密类型有
	switch mt {
	case api.MediaTypeAv:
		r, err := m.Av.GetFacetSummary(ctx, client.NewMediaRequest(ctx, &avv1.GetFacetSummaryRequest{Dim: dim, Value: value, TagIds: tagIDs}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetSummary(), nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.GetFacetSummary(ctx, client.NewMediaRequest(ctx, &uraanimev1.GetFacetSummaryRequest{Dim: dim, Value: value, TagIds: tagIDs}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetSummary(), nil
	case api.MediaTypeThreed:
		r, err := m.Threed.GetFacetSummary(ctx, client.NewMediaRequest(ctx, &threedv1.GetFacetSummaryRequest{Dim: dim, Value: value, TagIds: tagIDs}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetSummary(), nil
	case api.MediaTypeClip:
		r, err := m.Clip.GetFacetSummary(ctx, client.NewMediaRequest(ctx, &clipv1.GetFacetSummaryRequest{Dim: dim, Value: value, TagIds: tagIDs}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetSummary(), nil
	case api.MediaTypeVoice:
		r, err := m.Voice.GetFacetSummary(ctx, client.NewMediaRequest(ctx, &voicev1.GetFacetSummaryRequest{Dim: dim, Value: value, TagIds: tagIDs}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetSummary(), nil
	}
	return nil, shared.BadRequest(fmt.Sprintf("%s 没有维度说明", mt))
}

// facetValueCountOf 下游的取值统计 → 契约。没有的项省略 (契约: ⛔ 不发空串 / 空数组 / 0 年)。
func facetValueCountOf(s *facetv1.FacetStat) api.FacetValueCount {
	out := api.FacetValueCount{
		Value:      s.GetValue(),
		Count:      int(s.GetCount()),
		ImageUrl:   shared.OptStr(s.GetImageUrl()),
		Maker:      shared.OptStr(s.GetMaker()),
		FirstYear:  shared.OptInt(s.GetFirstYear()),
		LastYear:   shared.OptInt(s.GetLastYear()),
		LatestDate: shared.DateOf(s.GetLatestAt()),
	}
	if imgs := s.GetImageUrls(); len(imgs) > 0 {
		out.ImageUrls = &imgs
	}
	return out
}

// GetFacetSummary GET /api/v2/browse/facet-summary —— 维度页头部的说明与题材筛选。
//
// ⭐ 数字都在下游算 (作品集合与 by-facet 同一个匹配条件, count 等于点进去的总数);
// 网关只做门禁、路由与形状翻译, 标签名经 tag 服务解析 (与 /tags 同一做法)。
// ⛔ 门禁先于组合判断: mediaType 在查询参数里, 路径前缀门禁够不着 (与 by-facet 同理)。
func (h *Handler) GetFacetSummary(ctx context.Context, req api.GetFacetSummaryRequestObject) (api.GetFacetSummaryResponseObject, error) {
	p := req.Params
	if err := shared.RequireAdult(ctx, p.MediaType); err != nil {
		return nil, err
	}
	dim, tagIDs, err := summaryDim(p.MediaType, p.Field, p.Value)
	if err != nil {
		return nil, err
	}
	s, err := h.fetchFacetSummary(ctx, p.MediaType, dim, p.Value, tagIDs)
	if err != nil {
		return nil, err
	}
	return api.GetFacetSummary200JSONResponse(h.facetSummaryOf(ctx, p.MediaType, s)), nil
}

// summaryDim (类型, 维度) → 下游的说明维度。
//
//   - 题材 (tag): 私密类型且 by-facet 支持的才收; value 与 by-facet 的 tag 维度同一写法 (逗号分隔的 id, 同时含全部),
//     解析与上限沿用 tagIDs —— 两边各解析一遍时, 说明里的「N 部」与点进去的列表迟早对不上。
//   - 其余: 查 privateFacetDims (与排名同一张表)。
func summaryDim(mt api.MediaType, f api.FacetField, value string) (facetv1.Dim, []int64, error) {
	if f == api.FacetFieldTag && shared.IsAdultType(mt) && shared.FacetSupported(mt, f) {
		ids, err := tagIDs(value)
		if err != nil {
			return 0, nil, err
		}
		return facetv1.Dim_DIM_TAG, ids, nil
	}
	dim, ok := privateFacetDim(mt, f)
	if !ok {
		return 0, nil, shared.BadRequest(fmt.Sprintf("不支持的维度说明: %s 没有 %s (只有私密类型的人名 / 厂牌 / 品牌 / 系列 / 题材维度)", mt, f))
	}
	return dim, nil, nil
}

// facetSummaryOf 下游的说明 → 契约; 标签名取不到时是空串 (契约写明客户端跳过), ⛔ 不丢这一项。
// voice 另给 countParts: 下游按库拆开的件数 (kind_counts) 配上量词。
func (h *Handler) facetSummaryOf(ctx context.Context, mt api.MediaType, s *facetv1.FacetSummary) api.FacetSummary {
	out := api.FacetSummary{
		Count:     int(s.GetCount()),
		FirstYear: shared.OptInt(s.GetFirstYear()),
		LastYear:  shared.OptInt(s.GetLastYear()),
		TopMakers: nameCountsOf(s.GetTopMakers()),
		CoStars:   nameCountsOf(s.GetCoStars()),
	}
	if mt == api.MediaTypeVoice {
		counts := make(map[string]int, len(s.GetKindCounts()))
		for _, k := range s.GetKindCounts() {
			counts[k.GetName()] += int(k.GetCount())
		}
		parts := shared.VoiceCountParts(counts)
		out.CountParts = &parts
	}
	if tags := s.GetTags(); len(tags) > 0 {
		ids := make([]int64, 0, len(tags))
		for _, t := range tags {
			ids = append(ids, t.GetTagId())
		}
		names := h.tagNamesByID(ctx, ids)
		items := make([]api.TagCount, 0, len(tags))
		for _, t := range tags {
			items = append(items, api.TagCount{Id: t.GetTagId(), Name: names[t.GetTagId()], Count: int(t.GetCount())})
		}
		out.Tags = &items
	}
	return out
}

// nameCountsOf 没有时返回 nil (契约: 省略字段)。
func nameCountsOf(in []*facetv1.NameCount) *[]api.NameCount {
	if len(in) == 0 {
		return nil
	}
	out := make([]api.NameCount, 0, len(in))
	for _, n := range in {
		out = append(out, api.NameCount{Name: n.GetName(), Count: int(n.GetCount())})
	}
	return &out
}
