package browse

import (
	"context"
	"fmt"
	"strconv"

	"connectrpc.com/connect"

	albumv1 "github.com/bukahou/geass/gen/media/album/v1"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// BrowseByFacet GET /api/v2/browse/by-facet — 点"同一工作室 WHITE FOX"跳到该维度全部作品。
//
// # ⭐ 为什么这一个端点吃所有 facet 不违反"一 URL 一操作"
//
// 硬规则禁的是"根据输入决定【做什么】"。这里 (mediaType, field) 决定的是
// "用哪个索引查同一张表" —— 每个组合对应【一条固定的】下游 RPC,
// 是一张静态的路由表, 不是运行时的业务分支。
//
// ⚠️ 判据: 这张表是【全静态】的 —— 表里没有 if, 没有"看看 value 长什么样再决定"。
// 一旦有人想在这里加 "if value 含逗号则改调另一个 RPC", 那就变成分发了, 必须拆端点。
//
// ⚠️ 若 review 仍认为这是分发, 退路是按 field 拆成 10 个端点 (契约里已注明)。
func (h *Handler) BrowseByFacet(ctx context.Context, req api.BrowseByFacetRequestObject) (api.BrowseByFacetResponseObject, error) {
	p := req.Params

	// ⛔⛔ 成人门禁必须在【这里】做, 网关的 REST_ROLE_PREFIXES 够不着它。
	//
	// 那张表是按【路径前缀】判的, 而本端点把 mediaType 放在【查询参数】里 ——
	// /api/v2/browse/by-facet?mediaType=av 的路径与 mediaType=anime 完全相同。
	// ⚠️ 八个 related 端点没有这个问题 (/api/v2/browse/av/{id}/related 前缀命中),
	// 唯独这一个"维度写在参数里"的端点必须自己判。
	// ⛔ 删掉这段的后果是: 任何登录用户都能列出全部 av —— 而路径看起来人畜无害。
	if err := shared.RequireAdult(ctx, p.MediaType); err != nil {
		return nil, err
	}

	page, size := shared.PageParams(p.Limit, p.Cursor)

	cards, err := h.fetchFacet(ctx, p.MediaType, p.Field, p.Value, page, size)
	if err != nil {
		return nil, err
	}
	return api.BrowseByFacet200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(p.Limit, p.Cursor, len(cards))),
	}), nil
}

// fetchFacet 是那张静态路由表。
//
// ⚠️ 不支持的 (mediaType, field) 组合返回 400 而不是空列表 ——
// 空列表会让客户端以为"这个维度确实没有作品", 而实际是这个组合根本不存在。
func (h *Handler) fetchFacet(ctx context.Context, mt api.MediaType, f api.FacetField, v string, page, size int32) ([]api.MediaCard, error) {
	m := h.media
	switch {
	// ---- anime ----
	case mt == api.MediaTypeAnime && f == api.FacetFieldStudio:
		r, err := m.Anime.ListByStudio(ctx, client.NewMediaRequest(ctx, &animev1.ListByStudioRequest{Studio: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAnime && f == api.FacetFieldSeason:
		// ⚠️ value 是下游那种中文季度串 ("2026夏") —— RelatedGroup 原样给出、
		// 客户端原样带回。⛔ 网关不做 year+season → 串 的拼装:
		// 那个格式是下游的实现细节, 拼错了会静默查不到 (而不是报错)。
		r, err := m.Anime.ListBySeason(ctx, client.NewMediaRequest(ctx, &animev1.ListBySeasonRequest{Season: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAnime && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Anime.ListByTags(ctx, client.NewMediaRequest(ctx, &animev1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })

	// ---- movie ----
	case mt == api.MediaTypeMovie && f == api.FacetFieldActor:
		r, err := m.Movie.ListByActor(ctx, client.NewMediaRequest(ctx, &moviev1.ListByActorRequest{Actor: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeMovie && f == api.FacetFieldDirector:
		r, err := m.Movie.ListByDirector(ctx, client.NewMediaRequest(ctx, &moviev1.ListByDirectorRequest{Director: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeMovie && f == api.FacetFieldCountry:
		r, err := m.Movie.ListByCountry(ctx, client.NewMediaRequest(ctx, &moviev1.ListByCountryRequest{Country: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeMovie && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Movie.ListByTags(ctx, client.NewMediaRequest(ctx, &moviev1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })

	// ---- drama ----
	case mt == api.MediaTypeDrama && f == api.FacetFieldCountry:
		r, err := m.Drama.ListByCountry(ctx, client.NewMediaRequest(ctx, &dramav1.ListByCountryRequest{Country: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeDrama && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Drama.ListByTags(ctx, client.NewMediaRequest(ctx, &dramav1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) })

	// ---- av ----
	case mt == api.MediaTypeAv && f == api.FacetFieldActress:
		r, err := m.Av.ListByActress(ctx, client.NewMediaRequest(ctx, &avv1.ListByActressRequest{Actress: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAv && f == api.FacetFieldMaker:
		r, err := m.Av.ListByMaker(ctx, client.NewMediaRequest(ctx, &avv1.ListByMakerRequest{Maker: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAv && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Av.ListByTags(ctx, client.NewMediaRequest(ctx, &avv1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })

	// ---- uraanime ----
	case mt == api.MediaTypeUraanime && f == api.FacetFieldSeries:
		r, err := m.UraAnime.ListBySeries(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListBySeriesRequest{Series: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeUraanime && f == api.FacetFieldStudio:
		r, err := m.UraAnime.ListByStudio(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByStudioRequest{Studio: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeUraanime && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.UraAnime.ListByTags(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })

	// ---- threed ----
	case mt == api.MediaTypeThreed && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Threed.ListByTags(ctx, client.NewMediaRequest(ctx, &threedv1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromThreed(r.Msg.GetPage().GetItems()) })

	// ---- clip ----
	case mt == api.MediaTypeClip && f == api.FacetFieldActor:
		r, err := m.Clip.ListByActor(ctx, client.NewMediaRequest(ctx, &clipv1.ListByActorRequest{Actor: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromClip(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeClip && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Clip.ListByTags(ctx, client.NewMediaRequest(ctx, &clipv1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromClip(r.Msg.GetPage().GetItems()) })

	// ---- album ----
	case mt == api.MediaTypeAlbum && f == api.FacetFieldArtist:
		r, err := m.Album.SearchByArtist(ctx, client.NewMediaRequest(ctx, &albumv1.SearchByArtistRequest{Artist: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAlbum(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAlbum && f == api.FacetFieldCategory:
		r, err := m.Album.ListByCategory(ctx, client.NewMediaRequest(ctx, &albumv1.ListByCategoryRequest{Category: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAlbum(r.Msg.GetPage().GetItems()) })
	}
	return nil, connect.NewError(connect.CodeInvalidArgument,
		fmt.Errorf("不支持的筛选维度: %s 没有 %s", mt, f))
}

// cardsOrErr 把 "先判 err 再取值" 收成一句, 避免每个 case 重复四行。
func cardsOrErr(err error, get func() []api.MediaCard) ([]api.MediaCard, error) {
	if err != nil {
		return nil, err
	}
	return get(), nil
}

// tagIDs 把 facet 的 value 解析成 tag id 列表。
//
// tag 维度的 value 是 id (数字), 不是名字 —— 名字会重、会改, id 不会。
// 客户端从 Facet.Values 拿到的就是 id 串, 原样带回即可。
func tagIDs(v string) ([]int64, error) {
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("标签参数应为数字 id: %s", v))
	}
	return []int64{id}, nil
}

// errTagsUnsupported 该类型没有标签维度。
func errTagsUnsupported(mt api.MediaType) error {
	return fmt.Errorf("%s 没有标签维度", mt)
}
