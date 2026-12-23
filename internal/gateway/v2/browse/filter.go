package browse

import (
	"context"

	"golang.org/x/sync/errgroup"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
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
// anime 走字面路径 /browse/anime/query (QueryAnimeV2), 两者共用 queryFiltered。
func (h *Handler) QueryBrowseByType(ctx context.Context, req api.QueryBrowseByTypeRequestObject) (api.QueryBrowseByTypeResponseObject, error) {
	in := req.Body
	if in == nil {
		in = &api.BrowseQueryInput{}
	}
	page, err := h.queryFiltered(ctx, req.MediaType, in)
	if err != nil {
		return nil, err
	}
	return api.QueryBrowseByType200JSONResponse(page), nil
}

// queryFiltered 组合筛选的一页: 门禁 → 按能力表校验并翻成下游条件 → 严格分页 (游标带查询摘要) → 取数。
func (h *Handler) queryFiltered(ctx context.Context, mt api.MediaType, in *api.BrowseQueryInput) (api.MediaCardPage, error) {
	f, pg, err := filteredParams(ctx, mt, string(mt), in)
	if err != nil {
		return api.MediaCardPage{}, err
	}
	cards, total, err := h.fetchFiltered(ctx, mt, f, pg.Page, pg.PageSize)
	if err != nil {
		return api.MediaCardPage{}, err
	}
	return api.MediaCardPage{Items: cards, NextCursor: pg.NextCursor(len(cards)), Total: &total}, nil
}

// filteredParams 组合筛选类端点共用的前半段: 门禁 → 按能力表校验并翻成下游条件 → 严格分页 (游标带查询摘要)。
// scope 是端点在查询摘要里的名字 (/query 用类型名本身): 同一组条件在不同端点上是不同的查询, 游标不互通。
func filteredParams(ctx context.Context, mt api.MediaType, scope string, in *api.BrowseQueryInput) (*facetv1.Filter, shared.StrictPage, error) {
	// ⛔ 门禁先于一切校验与取数 (与 by-facet / tags 同一处判据表)。
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, shared.StrictPage{}, err
	}
	caps, err := filterCapsOf(mt)
	if err != nil {
		return nil, shared.StrictPage{}, err
	}
	f, err := caps.filterOf(mt, in)
	if err != nil {
		return nil, shared.StrictPage{}, err
	}
	key, err := queryKey(scope, f)
	if err != nil {
		return nil, shared.StrictPage{}, err
	}
	pg, err := shared.StrictPageParams(in.Limit, in.Cursor, key)
	if err != nil {
		return nil, shared.StrictPage{}, err
	}
	return f, pg, nil
}

// GetBrowseFilterOptions GET /api/v2/browse/{mediaType}/filter-options —— 某一类的筛选项。
//
// 排序 / 年份方式 / 维度来自 browseFilterCaps (与 /query 的校验同一张表); 部数来自下游 GetFilterCounts
// (与 ListByFilter 同一组条件函数), 题材名经 tag 服务解析; 维度的取值个数经 facetValueCount (与 top-facets 同一个下游调用)。
// 任何一项取不到都整个报错 (⛔ 不给缺了个数或名字的筛选项)。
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
	valueCounts, err := h.facetValueCounts(ctx, mt, caps.facets)
	if err != nil {
		return nil, err
	}
	out, err := caps.options(mt, counts, names, valueCounts)
	if err != nil {
		return nil, err
	}
	return api.GetBrowseFilterOptions200JSONResponse(out), nil
}

// facetValueCounts 这一类各个可选维度的取值个数, 并发取; 一个失败就整个失败。
func (h *Handler) facetValueCounts(ctx context.Context, mt api.MediaType, fields []api.FacetField) (map[api.FacetField]int, error) {
	n := make([]int, len(fields))
	g, gctx := errgroup.WithContext(ctx)
	for i, f := range fields {
		g.Go(func() error {
			c, err := h.facetValueCount(gctx, mt, f)
			n[i] = c
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	out := make(map[api.FacetField]int, len(fields))
	for i, f := range fields {
		out[f] = n[i]
	}
	return out, nil
}

// tagNamesOf 题材 id → 名字。tag 服务出错时返回错误 (⛔ 不给一排没有名字的题材); 个别 id 没有名字时是空串。
func (h *Handler) tagNamesOf(ctx context.Context, tags []*facetv1.TagIdCount) (map[int64]string, error) {
	ids := make([]int64, 0, len(tags))
	for _, t := range tags {
		ids = append(ids, t.GetTagId())
	}
	return h.tagNamesByIDs(ctx, ids)
}

// tagNamesByIDs 同 tagNamesOf, 直接给 id。
func (h *Handler) tagNamesByIDs(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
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
	//mediatype:except album song voice -- 同 browseFilterCaps
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListByFilter(ctx, client.NewMediaRequest(ctx, &animev1.ListByFilterRequest{Filter: f, Page: page, PageSize: size}))
		if err != nil {
			return nil, 0, err
		}
		return shared.CardsFromAnime(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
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
	//mediatype:except album song voice -- 同 browseFilterCaps
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.GetFilterCounts(ctx, client.NewMediaRequest(ctx, &animev1.GetFilterCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetCounts(), nil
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
