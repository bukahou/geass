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
	// singlesOnly / author 同理: 不传 = 零值 = 下游不加条件。成系列的门槛与作者的拆法都在下游。
	r, err := h.media.Voice.ListByOrder(ctx, client.NewMediaRequest(ctx, &voicev1.ListByOrderRequest{
		OrderBy:     voicev1.OrderField_ORDER_FIELD_CREATED_AT,
		Page:        page,
		PageSize:    size,
		VoiceType:   voiceType,
		SinglesOnly: p.SinglesOnly != nil && *p.SinglesOnly,
		Author:      derefStr(p.Author)}))
	if err != nil {
		return nil, err
	}
	cards := shared.CardsFromVoice(r.Msg.GetPage().GetItems())
	return api.ListVoice200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(p.Limit, p.Cursor, len(cards))),
	}), nil
}

// ListVoiceSeries GET /api/v2/browse/voice/series —— 成系列 (两集以上) 的系列清单。
//
// ⭐ 分组、计数、总时长、第一集都在下游 (voice.ListSeries); ⛔ 客户端不拿音声列表自己分组。
// ⛔ 门禁在取数之前 (与 ListVoice 同理, 两道独立的防线)。
func (h *Handler) ListVoiceSeries(ctx context.Context, req api.ListVoiceSeriesRequestObject) (api.ListVoiceSeriesResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	var voiceType string
	if req.Params.VoiceType != nil {
		voiceType = string(*req.Params.VoiceType)
	}
	r, err := h.media.Voice.ListSeries(ctx, client.NewMediaRequest(ctx, &voicev1.ListSeriesRequest{
		VoiceType: voiceType, Author: derefStr(req.Params.Author)}))
	if err != nil {
		return nil, err
	}
	items := make([]api.VoiceSeries, 0, len(r.Msg.GetItems()))
	for _, x := range r.Msg.GetItems() {
		items = append(items, api.VoiceSeries{
			Series: x.GetSeries(), Author: x.GetAuthor(), EpisodeCount: int(x.GetEpisodeCount()),
			TotalDurationSeconds: int(x.GetTotalDurationSec()), FirstEpisodeId: x.GetFirstEpisodeId(),
		})
	}
	return api.ListVoiceSeries200JSONResponse{Items: items}, nil
}

// derefStr 可选的字符串参数: 不传 = 空串 (下游的「不过滤」)。
func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ListVoiceAuthorWorks GET /api/v2/browse/voice/{id}/author-works —— 作品页「这位作者的其它音声」。
//
// ⭐ 拆作者、任一位匹配、去掉本集与同系列都在下游 (voice.ListAuthorOthers); 网关只做门禁、分页与形状翻译。
// ⛔ 门禁在取数之前 (与 ListVoice 同理)。
func (h *Handler) ListVoiceAuthorWorks(ctx context.Context, req api.ListVoiceAuthorWorksRequestObject) (api.ListVoiceAuthorWorksResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	p := req.Params
	page, size := shared.PageParams(p.Limit, p.Cursor)
	r, err := h.media.Voice.ListAuthorOthers(ctx, client.NewMediaRequest(ctx, &voicev1.ListAuthorOthersRequest{
		Id: req.Id, Page: page, PageSize: size}))
	if err != nil {
		return nil, err
	}
	pg := r.Msg.GetPage()
	cards := shared.CardsFromVoice(pg.GetItems())
	total := int(pg.GetTotal())
	return api.ListVoiceAuthorWorks200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(p.Limit, p.Cursor, len(cards))),
		Total:      &total,
	}), nil
}

// GetVoiceRelated GET /api/v2/browse/voice/{id}/related — 同一系列 / 同题材。
//
// ⛔ 无"同作者" (要的是「这位作者的其它音声」时用 ListVoiceAuthorWorks, 它按拆开的名字匹配)。
// ⚠️ sameSeries 与详情的 volumes 重复 (Web 用 volumes), 留着给还在用这一组的客户端。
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
