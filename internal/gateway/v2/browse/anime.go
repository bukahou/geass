package browse

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ListAnimeSeasons GET /api/v2/browse/anime/seasons — 在用季度清单 (新到旧)。
//
// 下游 ListUsedSeasons 返回 "2026夏" 这样的中文串与每季作品数 (一条 GROUP BY),
// 这里翻译成契约的 (year, season, count)。⚠️ 翻译只在 shared 里发生。
func (h *Handler) ListAnimeSeasons(ctx context.Context, _ api.ListAnimeSeasonsRequestObject) (api.ListAnimeSeasonsResponseObject, error) {
	resp, err := h.media.Anime.ListUsedSeasons(ctx, client.NewMediaRequest(ctx, &animev1.ListUsedSeasonsRequest{}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetItems()
	items := make([]api.SeasonRef, 0, len(raw))
	for _, sc := range raw {
		y, s, ok := shared.ParseSeasonKey(sc.GetSeason())
		if !ok {
			// DB 里混进别的写法时跳过该条, ⛔ 不报错 ——
			// 一条脏数据不该让整个季度目录打不开。
			continue
		}
		items = append(items, api.SeasonRef{Year: y, Season: api.Season(s), Count: int(sc.GetCount())})
	}
	// 新到旧。⚠️ 下游的顺序不做保证, 这里显式排。
	sort.Slice(items, func(i, j int) bool {
		return shared.SeasonSortKey(items[i].Year, string(items[i].Season)) >
			shared.SeasonSortKey(items[j].Year, string(items[j].Season))
	})
	return api.ListAnimeSeasons200JSONResponse{Items: items}, nil
}

// ListAnimeBySeason GET /api/v2/browse/anime/seasons/{year}/{season} — 单季度作品。
func (h *Handler) ListAnimeBySeason(ctx context.Context, req api.ListAnimeBySeasonRequestObject) (api.ListAnimeBySeasonResponseObject, error) {
	key := shared.SeasonKey(req.Year, string(req.Season))
	if key == "" {
		// ⛔ 不拼出一个查不到的键 —— 那会让调用方以为"查询成功但没有数据"。
		return nil, connect.NewError(connect.CodeInvalidArgument, shared.ErrBadSeason(string(req.Season)))
	}
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	r, err := h.media.Anime.ListBySeason(ctx, client.NewMediaRequest(ctx,
		&animev1.ListBySeasonRequest{Season: key, Page: page, PageSize: size}))
	if err != nil {
		return nil, err
	}
	cards := shared.CardsFromAnime(r.Msg.GetPage().GetItems())
	return api.ListAnimeBySeason200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(req.Params.Limit, req.Params.Cursor, len(cards))),
	}), nil
}

// ListAnimeAcrossSeasons GET /api/v2/browse/anime/by-season — 跨季度连续游标 (新到旧)。
//
// ⭐ 为什么需要它: 设计是"往下滚就是往回翻时间"。若客户端按单季度端点逐季拉,
// 滚到 2023 要串行 12 次请求, 每次都要等 —— 而站内只有 105 部动漫、46 个季度,
// 一条按发布日排序的游标列表就够了。
//
// ⚠️ 排序用下游的 release_date desc, 而不是 season 串的字典序 ——
// "2026夏" > "2026春" 在字典序里恰好成立, 但 "2026冬" 会排在最前 (冬<春<夏<秋
// 只是拼音巧合)。⛔ 不要依赖那个巧合。
func (h *Handler) ListAnimeAcrossSeasons(ctx context.Context, req api.ListAnimeAcrossSeasonsRequestObject) (api.ListAnimeAcrossSeasonsResponseObject, error) {
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	r, err := h.media.Anime.Query(ctx, client.NewMediaRequest(ctx, &animev1.QueryRequest{
		OrderBy: animev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: page, PageSize: size,
	}))
	if err != nil {
		return nil, err
	}
	raw := r.Msg.GetPage().GetItems()
	items := make([]api.AnimeSeasonCard, 0, len(raw))
	for _, a := range raw {
		if a == nil {
			continue
		}
		y, s, ok := shared.ParseSeasonKey(a.GetSeason())
		if !ok {
			// 季度串解不出来时仍然给卡, 只是不带 year/season ——
			// ⛔ 不跳过: 那会让"看得见的作品数"少于实际, 而且没有症状。
			y, s = 0, string(api.SeasonWinter)
		}
		items = append(items, api.AnimeSeasonCard{
			Card: shared.CardFromAnime(a), Year: y, Season: api.Season(s),
		})
	}
	next := shared.NextCursor(req.Params.Limit, req.Params.Cursor, len(items))
	return api.ListAnimeAcrossSeasons200JSONResponse{
		Items: items, NextCursor: shared.OptStr(next),
	}, nil
}

// QueryAnimeV2 POST /api/v2/browse/anime/query —— 动漫的组合筛选。
//
// ⭐ 与 /browse/{mediaType}/query 同一套请求体、同一张能力表、同一条下游 ListByFilter (queryFiltered);
// 动漫单独一个 handler 只因为这个字面路径先于 {mediaType} 匹配。
// 唯一多出的是旧字段 studios (见 animeQueryInput)。
func (h *Handler) QueryAnimeV2(ctx context.Context, req api.QueryAnimeV2RequestObject) (api.QueryAnimeV2ResponseObject, error) {
	in, err := animeQueryInput(req.Body)
	if err != nil {
		return nil, err
	}
	page, err := h.queryFiltered(ctx, api.MediaTypeAnime, in)
	if err != nil {
		return nil, err
	}
	return api.QueryAnimeV2200JSONResponse(page), nil
}

// animeQueryInput 把动漫的请求体翻成 BrowseQueryInput: 旧字段 studios 只收一个, 等价于 facets 里加一项 {studio}。
// 多于一个、或 facets 里也有 studio → 400 (⛔ 不静默只取第一个); 空数组 = 没给。
func animeQueryInput(body *api.AnimeQueryV2Input) (*api.BrowseQueryInput, error) {
	if body == nil {
		return &api.BrowseQueryInput{}, nil
	}
	in := &api.BrowseQueryInput{
		Order: body.Order, TagIds: body.TagIds, NoTags: body.NoTags,
		Years: body.Years, Decades: body.Decades, YearUnknown: body.YearUnknown,
		Facets: body.Facets, IsCompleted: body.IsCompleted, Limit: body.Limit, Cursor: body.Cursor,
	}
	studios := deref(body.Studios)
	facets := deref(body.Facets)
	switch {
	case len(studios) == 0:
	case len(studios) > 1:
		return nil, shared.BadRequest(fmt.Sprintf("studios 只收一个工作室 (收到 %d 个); 新客户端用 facets 里的 {field: studio}", len(studios)))
	case slices.ContainsFunc(facets, func(f api.BrowseFacetFilter) bool { return f.Field == api.FacetFieldStudio }):
		return nil, shared.BadRequest("studios 与 facets 里的 studio 不能同时给 (一个维度只能选一个值)")
	default:
		merged := append(slices.Clone(facets), api.BrowseFacetFilter{Field: api.FacetFieldStudio, Value: studios[0]})
		in.Facets = &merged
	}
	return in, nil
}

var _ = context.Background
