package browse

import (
	"context"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// QueryBrowseByType POST /api/v2/browse/{mediaType}/query —— 某一类的组合筛选 (类型页、全部页)。
//
// ⭐ body 1:1 映射到下游一条 ListByFilter (每类一条, 静态路由表), 每个字段都是那条 RPC 的条件;
// ⛔ 没有「填了哪个字段就调哪个 RPC」的分支。
// 这一类收哪些条件以 browseFilterCaps 为准 (与 /filter-options 同一张表), 表外的条件 400。
func (h *Handler) QueryBrowseByType(ctx context.Context, req api.QueryBrowseByTypeRequestObject) (api.QueryBrowseByTypeResponseObject, error) {
	mt := req.MediaType
	// ⛔ 门禁先于一切校验与取数 (与 by-facet / tags 同一处判据表)。
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	caps, err := filterCapsOf(mt)
	if err != nil {
		return nil, err
	}
	in := req.Body
	if in == nil {
		in = &api.BrowseQueryInput{}
	}
	f, err := caps.filterOf(mt, in)
	if err != nil {
		return nil, err
	}
	page, size, err := shared.StrictPageParams(in.Limit, in.Cursor)
	if err != nil {
		return nil, err
	}
	cards, total, err := h.fetchFiltered(ctx, mt, f, page, size)
	if err != nil {
		return nil, err
	}
	return api.QueryBrowseByType200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(in.Limit, in.Cursor, len(cards))),
		Total:      &total,
	}), nil
}

// GetBrowseFilterOptions GET /api/v2/browse/{mediaType}/filter-options —— 某一类的筛选项。
//
// 排序 / 年份方式 / 维度来自 browseFilterCaps (与 /query 的校验同一张表); 部数来自下游 GetFilterCounts
// (与 ListByFilter 同一组条件函数), 题材名经 tag 服务解析。
func (h *Handler) GetBrowseFilterOptions(ctx context.Context, req api.GetBrowseFilterOptionsRequestObject) (api.GetBrowseFilterOptionsResponseObject, error) {
	mt := req.MediaType
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	caps, err := filterCapsOf(mt)
	if err != nil {
		return nil, err
	}
	counts, err := h.fetchFilterCounts(ctx, mt)
	if err != nil {
		return nil, err
	}
	names, err := h.tagNamesOf(ctx, counts.GetTags())
	if err != nil {
		return nil, err
	}
	return api.GetBrowseFilterOptions200JSONResponse(caps.options(mt, counts, names)), nil
}

// tagNamesOf 题材 id → 名字。tag 服务出错时返回错误 (⛔ 不给一排没有名字的题材); 个别 id 没有名字时是空串。
func (h *Handler) tagNamesOf(ctx context.Context, tags []*facetv1.TagIdCount) (map[int64]string, error) {
	out := map[int64]string{}
	if len(tags) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(tags))
	for _, t := range tags {
		ids = append(ids, t.GetTagId())
	}
	resp, err := h.media.Tag.ListByIDs(ctx, client.NewMediaRequest(ctx, &tagv1.ListByIDsRequest{Ids: ids}))
	if err != nil {
		return nil, err
	}
	for _, t := range resp.Msg.GetItems() {
		out[t.GetId()] = t.GetName()
	}
	return out, nil
}

// fetchFiltered 静态路由表: 每类一条固定的 ListByFilter。返回本页卡片与符合条件的总数。
func (h *Handler) fetchFiltered(ctx context.Context, mt api.MediaType, f *facetv1.Filter, page, size int32) ([]api.MediaCard, int, error) {
	m := h.media
	switch mt {
	case api.MediaTypeMovie:
		r, err := m.Movie.ListByFilter(ctx, client.NewMediaRequest(ctx, &moviev1.ListByFilterRequest{Filter: f, Page: page, PageSize: size}))
		if err != nil {
			return nil, 0, err
		}
		return shared.CardsFromMovie(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
	case api.MediaTypeDrama:
		r, err := m.Drama.ListByFilter(ctx, client.NewMediaRequest(ctx, &dramav1.ListByFilterRequest{Filter: f, Page: page, PageSize: size}))
		if err != nil {
			return nil, 0, err
		}
		return shared.CardsFromDrama(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
	case api.MediaTypeAv:
		r, err := m.Av.ListByFilter(ctx, client.NewMediaRequest(ctx, &avv1.ListByFilterRequest{Filter: f, Page: page, PageSize: size}))
		if err != nil {
			return nil, 0, err
		}
		return shared.CardsFromAV(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.ListByFilter(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByFilterRequest{Filter: f, Page: page, PageSize: size}))
		if err != nil {
			return nil, 0, err
		}
		return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
	case api.MediaTypeThreed:
		r, err := m.Threed.ListByFilter(ctx, client.NewMediaRequest(ctx, &threedv1.ListByFilterRequest{Filter: f, Page: page, PageSize: size}))
		if err != nil {
			return nil, 0, err
		}
		return shared.CardsFromThreed(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
	case api.MediaTypeClip:
		r, err := m.Clip.ListByFilter(ctx, client.NewMediaRequest(ctx, &clipv1.ListByFilterRequest{Filter: f, Page: page, PageSize: size}))
		if err != nil {
			return nil, 0, err
		}
		return shared.CardsFromClip(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
	}
	_, err := filterCapsOf(mt)
	return nil, 0, err
}

// fetchFilterCounts 静态路由表: 每类一条固定的 GetFilterCounts。
func (h *Handler) fetchFilterCounts(ctx context.Context, mt api.MediaType) (*facetv1.FilterCounts, error) {
	m := h.media
	switch mt {
	case api.MediaTypeMovie:
		r, err := m.Movie.GetFilterCounts(ctx, client.NewMediaRequest(ctx, &moviev1.GetFilterCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetCounts(), nil
	case api.MediaTypeDrama:
		r, err := m.Drama.GetFilterCounts(ctx, client.NewMediaRequest(ctx, &dramav1.GetFilterCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetCounts(), nil
	case api.MediaTypeAv:
		r, err := m.Av.GetFilterCounts(ctx, client.NewMediaRequest(ctx, &avv1.GetFilterCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetCounts(), nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.GetFilterCounts(ctx, client.NewMediaRequest(ctx, &uraanimev1.GetFilterCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetCounts(), nil
	case api.MediaTypeThreed:
		r, err := m.Threed.GetFilterCounts(ctx, client.NewMediaRequest(ctx, &threedv1.GetFilterCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetCounts(), nil
	case api.MediaTypeClip:
		r, err := m.Clip.GetFilterCounts(ctx, client.NewMediaRequest(ctx, &clipv1.GetFilterCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetCounts(), nil
	}
	_, err := filterCapsOf(mt)
	return nil, err
}
