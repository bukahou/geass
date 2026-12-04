package browse

import (
	"context"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// actressDefaultLimit / actressMaxLimit 主演目录不分页 (dev 实测 39 位)。
const (
	actressDefaultLimit = 100
	actressMaxLimit     = 200
)

// ListAvActresses GET /api/v2/browse/av/actresses —— 主演 + 作品数。
//
// ⭐ 拆分合演、计数、排序、配图 (她最新发布那部的封面) 都在下游 (av.ListActressCounts), 网关只做门禁与形状翻译。
func (h *Handler) ListAvActresses(ctx context.Context, req api.ListAvActressesRequestObject) (api.ListAvActressesResponseObject, error) {
	// ⛔ 门禁在这里再判一次: REST_ROLE_PREFIXES 是配置, 漏配时这是唯一防线 (与 voice 同理)。
	if err := shared.RequireAdult(ctx, api.MediaTypeAv); err != nil {
		return nil, err
	}
	limit := actressDefaultLimit
	if req.Params.Limit != nil && *req.Params.Limit > 0 {
		limit = min(*req.Params.Limit, actressMaxLimit)
	}
	r, err := h.media.Av.ListActressCounts(ctx, client.NewMediaRequest(ctx, &avv1.ListActressCountsRequest{Limit: int32(limit)}))
	if err != nil {
		return nil, err
	}
	items := make([]api.ActressCount, 0, len(r.Msg.GetItems()))
	for _, a := range r.Msg.GetItems() {
		items = append(items, api.ActressCount{Name: a.GetName(), Count: int(a.GetCount()), ImageUrl: shared.OptStr(a.GetImageUrl())})
	}
	return api.ListAvActresses200JSONResponse{Items: items}, nil
}
