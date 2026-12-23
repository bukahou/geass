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

// listOrder 是"全量翻页"的两种顺序 —— /recent 与 /released 各占一种, 共用一张路由表。
//
// ⭐ 为什么不是给 /recent 加参数 (用户 2026-11-09 裁定, 设计稿「最新发布」D1 选 b):
// 一个地址一种顺序, 所有类型同一口径 —— album 在 /recent 里的历史例外不扩散到新接口,
// song 也能放进同一张表。
type listOrder int

const (
	// orderAdded 最新入库: created_at DESC, id DESC (album 例外: 发行日, 见下)。
	orderAdded listOrder = iota
	// orderReleased 最新发布: release_date DESC, id DESC; 发布日未知的沉底。
	orderReleased
)

// pickOrder 按顺序取下游的排序枚举。各资源的 OrderField 是不同的 Go 类型, 所以用泛型 ——
// ⛔ 不要为每个资源写一份 if/else, 那正是"复制 3 次必抽象"要防的。
func pickOrder[T any](o listOrder, added, released T) T {
	if o == orderReleased {
		return released
	}
	return added
}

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
//
// ⭐ albumGroup (只对 album 有效) 把专辑分成「专辑 / 单曲与 EP」各自翻页, 分组在下游 SQL 里做。
func (h *Handler) ListRecentByType(ctx context.Context, req api.ListRecentByTypeRequestObject) (api.ListRecentByTypeResponseObject, error) {
	mt := req.MediaType
	page, err := h.listPage(ctx, mt, req.Params.Limit, req.Params.Cursor, func(ctx context.Context, page, size int32) ([]api.MediaCard, error) {
		group, err := albumGroupOf(mt, req.Params.AlbumGroup)
		if err != nil {
			return nil, err
		}
		return h.fetchList(ctx, mt, orderAdded, group, page, size)
	})
	if err != nil {
		return nil, err
	}
	return api.ListRecentByType200JSONResponse(page), nil
}

// ListReleasedByType GET /api/v2/browse/{mediaType}/released —— 某一类的"最新发布"全量, 游标翻页。
//
// ⭐ 与 /recent 同一张路由表、同一套门禁与游标, 只换排序键 (release_date DESC, id DESC)。
// 发布日未知的作品排在最后 (D2) —— 那是 MySQL/TiDB 里 NULL 在 DESC 下的自然位置, ⛔ 不过滤、不顶替。
func (h *Handler) ListReleasedByType(ctx context.Context, req api.ListReleasedByTypeRequestObject) (api.ListReleasedByTypeResponseObject, error) {
	mt := req.MediaType
	page, err := h.listPage(ctx, mt, req.Params.Limit, req.Params.Cursor, func(ctx context.Context, page, size int32) ([]api.MediaCard, error) {
		return h.fetchList(ctx, mt, orderReleased, noAlbumGroup, page, size)
	})
	if err != nil {
		return nil, err
	}
	return api.ListReleasedByType200JSONResponse(page), nil
}

// pageFetcher 取某一类的第 page 页 (每页 size 条)。参数校验也放在它里面 —— 那样它一定在门禁之后。
type pageFetcher func(ctx context.Context, page, size int32) ([]api.MediaCard, error)

// listPage 是 /recent、/released、/rated 的公共流程: 门禁 → 游标 → 取数 → 下一页游标。
func (h *Handler) listPage(ctx context.Context, mt api.MediaType, limit *int, cursor *string, fetch pageFetcher) (api.MediaCardPage, error) {
	// ⛔⛔ 门禁必须在取数之前 —— 与 by-facet / tags / detail 同一处判据表。
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return api.MediaCardPage{}, err
	}
	page, size := shared.PageParams(limit, cursor)
	cards, err := fetch(ctx, page, size)
	if err != nil {
		return api.MediaCardPage{}, err
	}
	return api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(limit, cursor, len(cards))),
	}, nil
}

// fetchList 是那张静态路由表 (两种顺序共用, ⛔ 不复制第二份 switch)。
//
// ⚠️ 不支持的 (类型, 顺序) 返回 400 而不是空列表 —— 空列表会让客户端以为"这一类确实没有作品",
// 而实际是这个组合根本不走这里。
// group 只有 album 分支用到 (按 album_type 分组), 其余分支不看它。
func (h *Handler) fetchList(ctx context.Context, mt api.MediaType, order listOrder, group musicv1.AlbumGroup, page, size int32) ([]api.MediaCard, error) {
	m := h.media
	//mediatype:except voice -- 走 /browse/voice
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
			OrderBy: pickOrder(order, animev1.OrderField_ORDER_FIELD_CREATED_AT, animev1.OrderField_ORDER_FIELD_RELEASE_DATE),
			Page:    page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeDrama:
		r, err := m.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
			OrderBy: pickOrder(order, dramav1.OrderField_ORDER_FIELD_CREATED_AT, dramav1.OrderField_ORDER_FIELD_RELEASE_DATE),
			Page:    page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeMovie:
		r, err := m.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
			OrderBy: pickOrder(order, moviev1.OrderField_ORDER_FIELD_CREATED_AT, moviev1.OrderField_ORDER_FIELD_RELEASE_DATE),
			Page:    page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })

	// ⚠️⚠️ album 两种顺序【都是发行日】倒序 —— /recent 里这是历史例外, 与 library 的 album 段口径一致。
	// 理由是实测: 122 张专辑的 created_at 只有 4 个取值 (重建后一次性导入),
	// 按入库时间排等于按 id 排, "最新"就没有意义了。
	// ⇒ 正因为两边口径一致, "前 6 条对齐 recentCards"在 album 上同样成立。
	case api.MediaTypeAlbum:
		r, err := m.Music.ListAlbumsByOrder(ctx, client.NewMediaRequest(ctx, &musicv1.ListAlbumsByOrderRequest{
			Group: group, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeAv:
		r, err := m.Av.ListByOrder(ctx, client.NewMediaRequest(ctx, &avv1.ListByOrderRequest{
			OrderBy: pickOrder(order, avv1.OrderField_ORDER_FIELD_CREATED_AT, avv1.OrderField_ORDER_FIELD_RELEASE_DATE),
			Page:    page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeUraanime:
		r, err := m.UraAnime.ListByOrder(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByOrderRequest{
			OrderBy: pickOrder(order, uraanimev1.OrderField_ORDER_FIELD_CREATED_AT, uraanimev1.OrderField_ORDER_FIELD_RELEASE_DATE),
			Page:    page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeThreed:
		r, err := m.Threed.ListByOrder(ctx, client.NewMediaRequest(ctx, &threedv1.ListByOrderRequest{
			OrderBy: pickOrder(order, threedv1.OrderField_ORDER_FIELD_CREATED_AT, threedv1.OrderField_ORDER_FIELD_RELEASE_DATE),
			Page:    page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromThreed(r.Msg.GetPage().GetItems()) })

	case api.MediaTypeClip:
		r, err := m.Clip.ListByOrder(ctx, client.NewMediaRequest(ctx, &clipv1.ListByOrderRequest{
			OrderBy: pickOrder(order, clipv1.OrderField_ORDER_FIELD_CREATED_AT, clipv1.OrderField_ORDER_FIELD_RELEASE_DATE),
			Page:    page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromClip(r.Msg.GetPage().GetItems()) })

	// song 只在"最新发布"里: 借所在专辑最早的发行日 (D4c)。"最新入库"走 /browse/song。
	case api.MediaTypeSong:
		if order == orderReleased {
			r, err := m.Music.ListSongs(ctx, client.NewMediaRequest(ctx, &musicv1.ListSongsRequest{
				Order: musicv1.SongOrder_SONG_ORDER_RELEASE_DATE, Page: page, PageSize: size}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMusicSong(r.Msg.GetPage().GetItems()) })
		}
	}

	return nil, connect.NewError(connect.CodeInvalidArgument, errListUnsupported(mt, order))
}

// errListUnsupported 该 (类型, 顺序) 不走本路由表。
//
// ⚠️ 返回 400 而不是空列表 —— 空列表会让客户端以为"这一类确实没有作品",
// 而实际是它根本不该走这里。
func errListUnsupported(mt api.MediaType, order listOrder) error {
	//mediatype:except anime drama movie album av ura_anime threed clip -- 没有要特别说明的, 用最后那句
	switch {
	case mt == api.MediaTypeVoice && order == orderReleased:
		// ⛔ voice 没有发布日这一列 (用户 2026-11-09 裁定 D4a)。
		return fmt.Errorf("音声没有发布日, 不支持按最新发布翻页; 请走 /api/v2/browse/voice")
	case mt == api.MediaTypeVoice:
		// ⚠️ 同一个类型不该有两种"最新": 纯入库倒序会把 9 个系列里的 8 个整个倒过来,
		// 而那正是 2026-09-16 刚修掉的问题。
		return fmt.Errorf("音声请走 /api/v2/browse/voice (那里是系列聚合 + 组内集号正序)")
	case mt == api.MediaTypeSong:
		return fmt.Errorf("歌曲请走 /api/v2/browse/song")
	case order == orderReleased:
		return fmt.Errorf("%s 不支持按最新发布翻页", mt)
	}
	return fmt.Errorf("%s 不支持按最新入库翻页", mt)
}
