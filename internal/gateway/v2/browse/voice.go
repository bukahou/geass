package browse

import (
	"context"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ListVoice GET /api/v2/browse/voice — 全部音声, 最新入库在前。
//
// ⭐ 为什么单开这个端点: by-facet 必须带 field + value, 拿不到"不加筛选的全量";
// 而片库目录只给前 6 张。按系列 / 标签筛选仍走 by-facet。
//
// ⛔ 门禁必须在取数之前。路径前缀 /api/v2/browse/voice 也在网关的
// REST_ROLE_PREFIXES 里, 这里再判一次与 by-facet / detail 同一张表 —— 两道独立的防线。
func (h *Handler) ListVoice(ctx context.Context, req api.ListVoiceRequestObject) (api.ListVoiceResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	p := req.Params
	page, size := shared.PageParams(p.Limit, p.Cursor)
	// ⭐ 不传 = 空串 = 下游不加这个 WHERE ⇒ 与加参数之前【逐条等价】。
	// ⛔ 网关不校验取值也不做映射 —— 传错值查出空集, 那正是"传错了"该有的表现。
	//
	// ⚠️⚠️ 2026-09-17 实测更正: 契约里的 enum 是【文档性的, 不产生运行时效果】。
	// oapi-codegen 确实生成了 ListVoiceParamsVoiceType.Valid(), 但生成的 router
	// 【从不调用它】(全仓 .Valid() 零调用点) ⇒ ?voiceType=nope 返回 200 + 空列表, 不是 400。
	// ⛔ 此前这里写的是"枚举已由 OpenAPI 在解码时挡住" —— 那是从"契约里写了 enum"
	// 推断出来的, 没有实测过, 是错的。留着这句错的, 下一个人会据此以为非法值进不来。
	var voiceType string
	if p.VoiceType != nil {
		voiceType = string(*p.VoiceType)
	}
	r, err := h.media.Voice.ListByOrder(ctx, client.NewMediaRequest(ctx, &voicev1.ListByOrderRequest{
		OrderBy:   voicev1.OrderField_ORDER_FIELD_CREATED_AT,
		Page:      page,
		PageSize:  size,
		VoiceType: voiceType}))
	if err != nil {
		return nil, err
	}
	cards := shared.CardsFromVoice(r.Msg.GetPage().GetItems())
	return api.ListVoice200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(p.Limit, p.Cursor, len(cards))),
	}), nil
}

// GetVoiceRelated GET /api/v2/browse/voice/{id}/related — 同一系列 / 同题材。
//
// ⛔ 无"同作者": author 是多人拼接串 (「小烟、小琳」), 不是可匹配的维度。
func (h *Handler) GetVoiceRelated(ctx context.Context, req api.GetVoiceRelatedRequestObject) (api.GetVoiceRelatedResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	id := req.Id
	self, err := h.media.Voice.GetByID(ctx, client.NewMediaRequest(ctx, &voicev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	d := self.Msg.GetDetail()
	series := d.GetVoice().GetSeries()
	tagIDs := d.GetTagIds()

	gs := []group{
		{
			key: "sameSeries", label: "同一系列", value: series,
			field: api.FacetFieldSeries, typ: api.MediaTypeVoice,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Voice.ListBySeries(ctx, client.NewMediaRequest(ctx,
					&voicev1.ListBySeriesRequest{Series: series, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromVoice(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameTags", label: "同题材", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
			field: api.FacetFieldTag, typ: api.MediaTypeVoice, values: int64sToStrs(tagIDs),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if len(tagIDs) == 0 {
					return nil, nil
				}
				r, err := h.media.Voice.ListByTags(ctx, client.NewMediaRequest(ctx,
					&voicev1.ListByTagsRequest{TagIds: tagIDs, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromVoice(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetVoiceRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}
