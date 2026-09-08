package browse

import (
	"context"
	"sync"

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

// libraryPreview 目录页每行显示几张封面。
const libraryPreview = 3

// adultTypes 是需要 content:adult 才可见的类型。
//
// ⚠️ 与网关 REST_ROLE_PREFIXES 里的 /api/v2/browse/{av,uraanime,threed,clip}
// 【必须一致】。两处不一致的后果是: 门禁挡住了 related 端点, 但目录页仍然把
// count 显示出来 —— 无权者据此就能推出库里有多少 av。⛔ 改一处必须改两处。
//
// ⭐ 本表还是 by-facet 与 search 的门禁依据 (那两处前缀门禁够不着, 见 facet.go)。
var adultTypes = map[api.MediaType]bool{
	api.MediaTypeAv: true, api.MediaTypeUraanime: true,
	api.MediaTypeThreed: true, api.MediaTypeClip: true,
}

// GetLibraryOverview GET /api/v2/browse/library — 片库目录, 一次拿全。
//
// ⭐ 固定扇出: 无论调用者是谁, 都并发调同一组 ListByOrder。
// 这是聚合不是分发 —— 硬规则允许。
//
// ⚠️ sections 按调用者权限过滤: 无 content:adult 时成人类型【整段不返回】,
// ⛔ 不能只把 recentCards 清空却留下 count —— 那等于告诉未登录者库里有多少 av。
func (h *Handler) GetLibraryOverview(ctx context.Context, _ api.GetLibraryOverviewRequestObject) (api.GetLibraryOverviewResponseObject, error) {
	canAdult := shared.HasPermission(ctx, shared.PermContentAdult)

	type job struct {
		typ   api.MediaType
		fetch func(context.Context) ([]api.MediaCard, int, error)
	}
	jobs := []job{
		{api.MediaTypeAnime, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
				OrderBy: animev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromAnime(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeDrama, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
				OrderBy: dramav1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromDrama(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeMovie, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
				OrderBy: moviev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromMovie(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeAlbum, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Album.ListAll(ctx, client.NewMediaRequest(ctx, &albumv1.ListAllRequest{Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromAlbum(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeAv, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Av.ListByOrder(ctx, client.NewMediaRequest(ctx, &avv1.ListByOrderRequest{
				OrderBy: avv1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromAV(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeUraanime, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.UraAnime.ListByOrder(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByOrderRequest{
				OrderBy: uraanimev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeThreed, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Threed.ListByOrder(ctx, client.NewMediaRequest(ctx, &threedv1.ListByOrderRequest{
				OrderBy: threedv1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromThreed(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeClip, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Clip.ListByOrder(ctx, client.NewMediaRequest(ctx, &clipv1.ListByOrderRequest{
				OrderBy: clipv1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromClip(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
	}

	type res struct {
		cards []api.MediaCard
		count int
		ok    bool
	}
	out := make([]res, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		if adultTypes[j.typ] && !canAdult {
			continue // ⭐ 整段不返回, ⛔ 不是"返回空 count"
		}
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			cards, n, err := j.fetch(ctx)
			if err != nil {
				// ⚠️ 单类型失败 = 该段省略。目录页少一行好过整页 500。
				return
			}
			out[i] = res{cards: cards, count: n, ok: true}
		}(i, j)
	}
	wg.Wait()

	sections := make([]api.LibrarySection, 0, len(jobs))
	for i, j := range jobs {
		if !out[i].ok {
			continue
		}
		cards := out[i].cards
		sections = append(sections, api.LibrarySection{
			MediaType:   j.typ,
			Count:       out[i].count,
			RecentCards: &cards,
			// following / updates 属个人层, 第二批 library 服务上线后填。
			// ⛔ 现在不发这两个字段 (契约里它们是可选的), 而不是发 0 ——
			// 0 会被客户端显示成"你一部都没在追", 那是【错误信息】而不是缺失。
		})
	}
	return api.GetLibraryOverview200JSONResponse{
		Body: api.LibraryOverview{Sections: sections},
		// ⚠️ private 而非 public: 本响应【按调用者权限过滤】——
		// 有 content:adult 的人看到 8 段, 没有的看到 4 段。
		// 若给 public, CDN / 共享缓存会把某一方的结果发给另一方。
		Headers: api.GetLibraryOverview200ResponseHeaders{CacheControl: shared.OptStr("private, max-age=0")},
	}, nil
}
