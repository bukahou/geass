package me

import (
	"context"
	"math"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// SetRating PUT /api/v2/me/ratings/{mediaType}/{id}。⇒ favorite.SetRating 一条固定 RPC。
//
// ⭐ 幂等: favorite 对「已是同一分数」回成功 + unchanged, 这里一律 204。
// ⛔ 可打分的类型、1–5 的范围都是 favorite 的规则, 网关不另判 —— 下游回 invalid_argument 就原样成 400。
// 私密类型的门禁与收藏的写入相同 (shared.RequireAdult)。
func (h *Handler) SetRating(ctx context.Context, req api.SetRatingRequestObject) (api.SetRatingResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("缺少请求体")
	}
	if err := shared.RequireAdult(ctx, req.MediaType); err != nil {
		return nil, err
	}
	mt, err := downstreamType(req.MediaType)
	if err != nil {
		return nil, err
	}
	// 协议转换的守卫: 下游字段是 int32, 超出的值截断后可能恰好落进 1–5 —— 先挡掉, ⛔ 不让截断改变语义
	stars := req.Body.Stars
	if stars < math.MinInt32 || stars > math.MaxInt32 {
		return nil, badRequest("参数 stars 超出范围")
	}
	if _, err := h.favorite.SetRating(ctx, client.NewMediaRequest(ctx, &favoritev1.SetRatingRequest{
		MediaType: mt, MediaId: req.Id, Stars: int32(stars),
	})); err != nil {
		return nil, err
	}
	return api.SetRating204Response{}, nil
}

// ClearRating DELETE /api/v2/me/ratings/{mediaType}/{id}。⇒ favorite.ClearRating。
//
// ⭐ 幂等: 没打过分也 204 (favorite 回成功 + not_rated)。与取消收藏相同, 不要求 content:adult ——
// 只删调用者自己的记录, 不读出任何作品信息。
func (h *Handler) ClearRating(ctx context.Context, req api.ClearRatingRequestObject) (api.ClearRatingResponseObject, error) {
	mt, err := downstreamType(req.MediaType)
	if err != nil {
		return nil, err
	}
	if _, err := h.favorite.ClearRating(ctx, client.NewMediaRequest(ctx, &favoritev1.ClearRatingRequest{
		MediaType: mt, MediaId: req.Id,
	})); err != nil {
		return nil, err
	}
	return api.ClearRating204Response{}, nil
}
