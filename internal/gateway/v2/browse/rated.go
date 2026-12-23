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

// ListRatedByType GET /api/v2/browse/{mediaType}/rated —— 某一类按评分从高到低, 游标翻页。
//
// ⭐ 与 /recent、/released 同一套门禁与游标 (listPage), 只换下游的排序键: ListByOrder(RATING)。
// 排序串由 media/shared.StableOrder 生成 (rating DESC, id DESC) —— 同分作品很多, 第二键保证翻页不跳不重;
// 评分为 NULL 的在 DESC 下自然排在最后, 为 0 (= 无评分) 的也在最后 (站内实测最低分 3.6)。
func (h *Handler) ListRatedByType(ctx context.Context, req api.ListRatedByTypeRequestObject) (api.ListRatedByTypeResponseObject, error) {
	mt := req.MediaType
	page, err := h.listPage(ctx, mt, req.Params.Limit, req.Params.Cursor, func(ctx context.Context, page, size int32) ([]api.MediaCard, error) {
		return h.fetchRated(ctx, mt, page, size)
	})
	if err != nil {
		return nil, err
	}
	return api.ListRatedByType200JSONResponse(page), nil
}

// fetchRated 按评分取第 page 页 —— 静态路由表, 每个类型一条固定的 ListByOrder(RATING)。
//
// ⚠️ 只有 anime / movie / drama 有评分列; 其余类型 400 而不是空列表
// (空列表会让客户端以为"这一类没有作品")。/spotlight 的候选也从这里取。
func (h *Handler) fetchRated(ctx context.Context, mt api.MediaType, page, size int32) ([]api.MediaCard, error) {
	m := h.media
	//mediatype:except album song av ura_anime threed clip voice -- 只有 anime / movie / drama 有评分
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
			OrderBy: animev1.OrderField_ORDER_FIELD_RATING, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })
	case api.MediaTypeMovie:
		r, err := m.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
			OrderBy: moviev1.OrderField_ORDER_FIELD_RATING, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })
	case api.MediaTypeDrama:
		r, err := m.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
			OrderBy: dramav1.OrderField_ORDER_FIELD_RATING, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) })
	}
	return nil, shared.BadRequest(fmt.Sprintf("%s 没有评分 (目前只有 anime / movie / drama 有), 不支持按评分取作品", mt))
}
