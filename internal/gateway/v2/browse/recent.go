package browse

import (
	"context"
	"fmt"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ListRecentByType GET /api/v2/browse/{mediaType}/recent —— 某一类的"最新入库"全量, 游标翻页。
//
// ⭐ 它补的是一个【契约级的空洞】: recentCards 上限 6, 而此前没有任何端点能拿到
// 某一类的第 7 部最新入库 (by-facet 必须带 field+value, 拿不到不加筛选的全量)。
//
// ⭐⭐ 与 recentCards 【同一把排序键】—— 两边都走下游同一个 ListByOrder,
// 排序串由 media/shared.StableOrder() 唯一生成 (created_at DESC, id DESC)。
// ⇒ 第 1 页前 6 条恰好等于货架那 6 张。⛔ 这是结构性保证, 不是巧合,
// 谁要改其中一边的排序, 另一边必须同时改, 否则"点全部进去却从别的东西开始"。
//
// ⚠️ 用 {mediaType} 分发【不违反】契约里"⛔ 不做 {mediaType} 分发"那条 ——
// 那条写在「browse · 相关(推荐)」的段落标题上, 管的是【每类推荐维度都不同】的场景
// (动漫同季度 / 里番同系列 / 专辑同歌手, 走的是不同的下游 RPC)。
// 本端点每个值对应【一条固定的】ListByOrder, 与 /browse/{mediaType}/tags 同构 —— 静态路由表。
func (h *Handler) ListRecentByType(ctx context.Context, req api.ListRecentByTypeRequestObject) (api.ListRecentByTypeResponseObject, error) {
	// ⛔⛔ 门禁必须在取数之前 —— 与 by-facet / tags / detail 同一处判据表。
	if err := shared.RequireAdult(ctx, req.MediaType); err != nil {
		return nil, err
	}
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)

	cards, err := h.fetchRecent(ctx, req.MediaType, page, size)
	if err != nil {
		return nil, err
	}
	return api.ListRecentByType200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(req.Params.Limit, req.Params.Cursor, len(cards))),
	}), nil
}

// fetchRecent 是那张静态路由表。
//
// ⚠️ 不支持的类型返回 400 而不是空列表 —— 空列表会让客户端以为"这一类确实没有作品",
// 而实际是这个类型根本不走这个端点。
func (h *Handler) fetchRecent(ctx context.Context, mt api.MediaType, page, size int32) ([]api.MediaCard, error) {
	m := h.media
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
			OrderBy: animev1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeDrama:
		r, err := m.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
			OrderBy: dramav1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeMovie:
		r, err := m.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
			OrderBy: moviev1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })

	// ⚠️⚠️ album 按【发行日】倒序, ⛔ 不是入库时刻 —— 与 library 的 album 段口径一致。
	// 理由是实测: 122 张专辑的 created_at 只有 4 个取值 (重建后一次性导入),
	// 按入库时间排等于按 id 排, "最新"就没有意义了。
	// ⇒ 正因为两边口径一致, "前 6 条对齐 recentCards"在 album 上同样成立。
	case api.MediaTypeAlbum:
		r, err := m.Music.ListAlbumsByOrder(ctx, client.NewMediaRequest(ctx, &musicv1.ListAlbumsByOrderRequest{
			Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeAv:
		r, err := m.Av.ListByOrder(ctx, client.NewMediaRequest(ctx, &avv1.ListByOrderRequest{
			OrderBy: avv1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeUraanime:
		r, err := m.UraAnime.ListByOrder(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByOrderRequest{
			OrderBy: uraanimev1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeThreed:
		r, err := m.Threed.ListByOrder(ctx, client.NewMediaRequest(ctx, &threedv1.ListByOrderRequest{
			OrderBy: threedv1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromThreed(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeClip:
		r, err := m.Clip.ListByOrder(ctx, client.NewMediaRequest(ctx, &clipv1.ListByOrderRequest{
			OrderBy: clipv1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromClip(r.Msg.GetPage().GetItems()) })
	}

	// ⛔ voice 走 /browse/voice (系列聚合 + 组内集号正序), song 走 /browse/song。
	// ⚠️ 同一个类型不该有两种顺序: 纯入库倒序会把 9 个系列里的 8 个整个倒过来,
	// 而那正是 2026-09-16 刚修掉的问题。
	return nil, connect.NewError(connect.CodeInvalidArgument,
		errRecentUnsupported(mt))
}

// errRecentUnsupported 该类型不走本端点。
//
// ⚠️ 返回 400 而不是空列表 —— 空列表会让客户端以为"这一类确实没有作品",
// 而实际是它根本不该走这里。
func errRecentUnsupported(mt api.MediaType) error {
	if mt == api.MediaTypeVoice {
		return fmt.Errorf("音声请走 /api/v2/browse/voice (那里是系列聚合 + 组内集号正序)")
	}
	if mt == api.MediaTypeSong {
		return fmt.Errorf("歌曲请走 /api/v2/browse/song")
	}
	return fmt.Errorf("%s 不支持按最新入库翻页", mt)
}
