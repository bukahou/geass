package me

import (
	"context"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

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
// ⭐ 领域 (公开 / 私密, 缺省公开) 由下游在数据库里过滤, 见 shared.ResolveMeDomain。
// ⭐ 按「上一页最后一条」翻页: 从这份列表点进作品取消收藏再回来接着翻, 按 offset 取下一页会漏掉同样多的几部。
func (h *Handler) ListFavorites(ctx context.Context, req api.ListFavoritesRequestObject) (api.ListFavoritesResponseObject, error) {
	f, err := shared.ResolveMeDomain(ctx, req.Params.Domain, req.Params.MediaType)
	if err != nil {
		return nil, err
	}
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	resp, err := h.favorite.List(ctx, client.NewMediaRequest(ctx, &favoritev1.ListRequest{
		MediaType: f.Single, MediaTypes: f.Set, Page: page, PageSize: size,
		After: favoritePositionRequest(shared.DecodeRowCursor(req.Params.Cursor)),
	}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetPage().GetItems()
	var fails shared.Failures
	shared.AddUnfetched(ctx, &fails, "me.favorites", raw)
	fetched := 0
	cards := make([]api.MediaCard, 0, len(raw))
	for _, it := range raw {
		if it.GetMediaInfo() != nil {
			fetched++
		}
		if c, ok := cardFromFavorite(it); ok {
			cards = append(cards, c)
		}
	}
	if err := fails.ErrIfEmpty(fetched); err != nil {
		return nil, err
	}
	// total = 下游按同一组类型过滤数出的总数 (没取到的、作品已删的也算在内), ⛔ 不让客户端累加各页
	total := int(resp.Msg.GetPage().GetTotal())
	return api.ListFavorites200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextRowCursor(req.Params.Limit, req.Params.Cursor, len(raw), favoritePositionOf(resp.Msg.GetLast()))),
		Total:      &total,
		Missing:    fails.Missing(),
	}), nil
}

// favoritePositionRequest 游标里的位置 → 下游的 after; 没有位置为 nil (下游按 page 取)。
func favoritePositionRequest(p *shared.RowPosition) *favoritev1.ListPosition {
	if p == nil {
		return nil
	}
	return &favoritev1.ListPosition{CreatedAt: timestamppb.New(p.SortedAt), Id: p.RowID}
}

// favoritePositionOf 下游给的这一页最后一条 → 游标里的位置; 没给为 nil。
func favoritePositionOf(p *favoritev1.ListPosition) *shared.RowPosition {
	if p == nil {
		return nil
	}
	return &shared.RowPosition{SortedAt: p.GetCreatedAt().AsTime(), RowID: p.GetId()}
}

// AddFavorite POST /api/v2/me/favorites。
//
// ⭐ 幂等: 重复收藏同样回 204。favorite 服务本身已幂等 (已收藏时回成功 + already_favorited)。
// ⛔ 不把"已收藏"透成 409 —— 客户端弱网重试时收到 409 只能再写一遍判断,
// 而"收藏"这个动作的期望结果是"收藏了", 重复请求的结果完全一样。
// ⚠️ 仍容忍下游的 AlreadyExists: 滚动发布期间旧版 favorite 还会对"已收藏"报这个错。
func (h *Handler) AddFavorite(ctx context.Context, req api.AddFavoriteRequestObject) (api.AddFavoriteResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("缺少请求体")
	}
	if err := shared.RequireAdult(ctx, req.Body.MediaType); err != nil {
		return nil, err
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
// ⭐ 同样幂等: 删除的期望结果是"它不在收藏里", 而重复删除后这一点依然成立。
// favorite 服务对"本来就没收藏"回成功 + not_favorited;
// ⚠️ 仍容忍下游的 NotFound: 滚动发布期间旧版 favorite 还会对"本来就没收藏"报这个错。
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
