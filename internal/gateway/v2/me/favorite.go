package me

import (
	"context"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// batchCheckMax 一次最多查多少个 id。
//
// ⚠️ 有上限是因为它拼进 SQL 的 IN 列表; 无上限的批量接口是一个
// "客户端一行代码就能打垮下游"的入口。超限【截断并照常返回】而不是 400 ——
// 列表页少点亮几颗心比整页报错好。
const batchCheckMax = 100

// ListFavorites GET /api/v2/me/favorites。⇒ favorite.List 一条固定 RPC。
func (h *Handler) ListFavorites(ctx context.Context, req api.ListFavoritesRequestObject) (api.ListFavoritesResponseObject, error) {
	mt, err := optDownstreamType(req.Params.MediaType)
	if err != nil {
		return nil, err
	}
	cards, next, err := h.listFavorites(ctx, mt, req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	return api.ListFavorites200JSONResponse(api.MediaCardPage{Items: cards, NextCursor: shared.OptStr(next)}), nil
}

// ListFollowing GET /api/v2/me/following —— 追番。
//
// ⭐ 建模 (用户 2026-09-08 裁定): 追番【复用 favorites】, 不另建表 ——
// "收藏一部动漫"与"追这部番"在本站是同一件事。
//
// ⚠️ 它与 /me/favorites?mediaType=anime 当前返回相同结果, 这是【有意的】:
// 独立成一个 URL 是为了让客户端的追番页不必知道这个实现选择。将来若把两者
// 拆开 (比如追番要加更新提醒), 改的是本函数的下游, ⛔ 客户端一行不用动。
func (h *Handler) ListFollowing(ctx context.Context, req api.ListFollowingRequestObject) (api.ListFollowingResponseObject, error) {
	cards, next, err := h.listFavorites(ctx, "anime", req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	return api.ListFollowing200JSONResponse(api.MediaCardPage{Items: cards, NextCursor: shared.OptStr(next)}), nil
}

// listFavorites 是上面两个端点共用的取数 —— ⛔ 两处各写一遍必然漂移。
func (h *Handler) listFavorites(ctx context.Context, mediaType string, limit *int, cursor *string) ([]api.MediaCard, string, error) {
	page, size := shared.PageParams(limit, cursor)
	resp, err := h.favorite.List(ctx, client.NewMediaRequest(ctx, &favoritev1.ListRequest{
		MediaType: mediaType, Page: page, PageSize: size,
	}))
	if err != nil {
		return nil, "", err
	}
	raw := resp.Msg.GetPage().GetItems()
	cards := make([]api.MediaCard, 0, len(raw))
	for _, it := range raw {
		if c, ok := cardFromFavorite(it); ok {
			cards = append(cards, c)
		}
	}
	return cards, shared.NextCursor(limit, cursor, len(raw)), nil
}

// AddFavorite POST /api/v2/me/favorites。
//
// ⭐ 幂等: 下游对"已收藏"返回 AlreadyExists, 这里吞掉当作成功。
// ⛔ 不把它透成 409 —— 客户端弱网重试时收到 409 只能再写一遍判断,
// 而"收藏"这个动作的期望结果是"收藏了", 重复请求的结果完全一样。
func (h *Handler) AddFavorite(ctx context.Context, req api.AddFavoriteRequestObject) (api.AddFavoriteResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("缺少请求体")
	}
	mt, err := downstreamType(req.Body.MediaType)
	if err != nil {
		return nil, err
	}
	_, err = h.favorite.Add(ctx, client.NewMediaRequest(ctx, &favoritev1.AddRequest{
		MediaType: mt, MediaId: req.Body.MediaId,
	}))
	if err != nil && connect.CodeOf(err) != connect.CodeAlreadyExists {
		return nil, err
	}
	return api.AddFavorite204Response{}, nil
}

// RemoveFavorite DELETE /api/v2/me/favorites/{mediaType}/{id}。
//
// ⭐ 同样幂等: 下游对"本来就没收藏"返回 NotFound, 这里吞掉。
// 删除的期望结果是"它不在收藏里", 而重复删除后这一点依然成立。
func (h *Handler) RemoveFavorite(ctx context.Context, req api.RemoveFavoriteRequestObject) (api.RemoveFavoriteResponseObject, error) {
	mt, err := downstreamType(req.MediaType)
	if err != nil {
		return nil, err
	}
	_, err = h.favorite.Remove(ctx, client.NewMediaRequest(ctx, &favoritev1.RemoveRequest{
		MediaType: mt, MediaId: req.Id,
	}))
	if err != nil && connect.CodeOf(err) != connect.CodeNotFound {
		return nil, err
	}
	return api.RemoveFavorite204Response{}, nil
}

// CheckFavorites GET /api/v2/me/favorites/status —— 列表页一次点亮所有心形。
//
// ⇒ favorite.BatchCheck。⛔ 不要退化成每张卡一次单查。
func (h *Handler) CheckFavorites(ctx context.Context, req api.CheckFavoritesRequestObject) (api.CheckFavoritesResponseObject, error) {
	mt, err := downstreamType(req.Params.MediaType)
	if err != nil {
		return nil, err
	}
	ids := parseIDs(req.Params.Ids)
	if len(ids) == 0 {
		// ⛔ 不打下游: 空输入的答案一定是空集合。
		return api.CheckFavorites200JSONResponse{FavoritedIds: []int64{}}, nil
	}
	resp, err := h.favorite.BatchCheck(ctx, client.NewMediaRequest(ctx, &favoritev1.BatchCheckRequest{
		MediaType: mt, MediaIds: ids,
	}))
	if err != nil {
		return nil, err
	}
	got := resp.Msg.GetFavoritedIds()
	if got == nil {
		got = []int64{}
	}
	return api.CheckFavorites200JSONResponse{FavoritedIds: got}, nil
}

// parseIDs 解析逗号分隔的 id 串。
//
// ⚠️ 解不出来的项【跳过】而不是报错: 这个参数是客户端从上一页的卡片拼出来的,
// 中间混进一个空串或脏值时, 正确表现是少点亮一颗心, ⛔ 不是整页 400。
func parseIDs(raw string) []int64 {
	parts := strings.Split(raw, ",")
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		out = append(out, id)
		if len(out) == batchCheckMax {
			break // 超限截断, 见 batchCheckMax
		}
	}
	return out
}
