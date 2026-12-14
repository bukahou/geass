package browse

import (
	"context"
	"errors"
	"strings"

	"connectrpc.com/connect"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ListVoice GET /api/v2/browse/voice — 全部音声, 最新入库在前。
//
// ⭐ 为什么单开这个端点: by-facet 必须带 field + value, 拿不到"不加筛选的全量";
// 而片库目录只给前 6 张。作者 / 题材可以在这里与类型、出品方、季、单篇一起筛 (匹配规则都在下游)。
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
	sc, err := voiceScopeOf(p.Studio, p.SeasonNo, p.NoStudio)
	if err != nil {
		return nil, err
	}
	author, err := voiceAuthorOf(p.Author)
	if err != nil {
		return nil, err
	}
	// 题材: 写法与 by-facet 的 tag 参数同一个解析 (逗号分隔、去重、上限), 两处各解析一遍迟早不一致。
	tags, err := facetTagFilter(api.MediaTypeVoice, p.Tag)
	if err != nil {
		return nil, err
	}
	// singlesOnly 同理: 不传 = 零值 = 下游不加条件。成系列的门槛在下游。
	r, err := h.media.Voice.ListByOrder(ctx, client.NewMediaRequest(ctx, &voicev1.ListByOrderRequest{
		OrderBy:     voicev1.OrderField_ORDER_FIELD_CREATED_AT,
		Page:        page,
		PageSize:    size,
		VoiceType:   voiceType,
		SinglesOnly: p.SinglesOnly != nil && *p.SinglesOnly,
		Studio:      sc.studio, Season: sc.season, NoStudio: sc.noStudio,
		AuthorName: author, TagIds: tags}))
	if err != nil {
		return nil, err
	}
	cards := shared.CardsFromVoice(r.Msg.GetPage().GetItems())
	return api.ListVoice200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(p.Limit, p.Cursor, len(cards))),
	}), nil
}

// ListVoiceSeries GET /api/v2/browse/voice/series —— 成系列 (两集以上) 的系列清单与「出品方 · 季」分组。
//
// ⭐ 分组、排序、计数、总时长、第一集都在下游 (voice.ListSeries); ⛔ 客户端不拿音声列表自己分组。
// ⛔ 门禁在取数之前 (与 ListVoice 同理, 两道独立的防线)。
func (h *Handler) ListVoiceSeries(ctx context.Context, req api.ListVoiceSeriesRequestObject) (api.ListVoiceSeriesResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	p := req.Params
	var voiceType string
	if p.VoiceType != nil {
		voiceType = string(*p.VoiceType)
	}
	sc, err := voiceScopeOf(p.Studio, p.SeasonNo, p.NoStudio)
	if err != nil {
		return nil, err
	}
	author, err := voiceAuthorOf(p.Author)
	if err != nil {
		return nil, err
	}
	r, err := h.media.Voice.ListSeries(ctx, client.NewMediaRequest(ctx, &voicev1.ListSeriesRequest{
		VoiceType: voiceType, Studio: sc.studio, Season: sc.season, NoStudio: sc.noStudio, AuthorName: author}))
	if err != nil {
		return nil, err
	}
	groups := make([]api.VoiceSeriesGroup, 0, len(r.Msg.GetGroups()))
	for _, g := range r.Msg.GetGroups() {
		groups = append(groups, api.VoiceSeriesGroup{
			Studio: shared.OptStr(g.GetStudio()), SeasonNo: shared.OptInt(g.GetSeason()), Items: voiceSeriesOf(g.GetItems())})
	}
	return api.ListVoiceSeries200JSONResponse{Items: voiceSeriesOf(r.Msg.GetItems()), Groups: &groups}, nil
}

// voiceSeriesOf 下游的系列 → 契约。集数的量词按系列的类型 (下游给, 看第一集) 从 shared.VoiceMeasureWord 取:
// 不带 voiceType 的请求里两个库的系列混在一起, 只能逐项给; 下游没给类型 (旧版 media) 时是音声不分库的「集」。
func voiceSeriesOf(xs []*voicev1.SeriesSummary) []api.VoiceSeries {
	out := make([]api.VoiceSeries, 0, len(xs))
	for _, x := range xs {
		out = append(out, api.VoiceSeries{
			Series: x.GetSeries(), Author: x.GetAuthor(), EpisodeCount: int(x.GetEpisodeCount()),
			MeasureWord:          shared.VoiceMeasureWord(api.VoiceType(x.GetVoiceType())),
			TotalDurationSeconds: int(x.GetTotalDurationSec()), FirstEpisodeId: x.GetFirstEpisodeId(),
			Studio: shared.OptStr(x.GetStudio()), SeasonNo: shared.OptInt(x.GetSeason()),
		})
	}
	return out
}

// ListVoiceStudios GET /api/v2/browse/voice/studios —— 出品方 → 季的清单与计数 (分类页的出品方 / 季胶囊)。
//
// ⭐ 计数与排序都在下游 (voice.ListStudios), 按库拆开的件数也是下游数的; 网关只做门禁、形状翻译与配量词。⛔ 门禁在取数之前。
func (h *Handler) ListVoiceStudios(ctx context.Context, _ api.ListVoiceStudiosRequestObject) (api.ListVoiceStudiosResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	r, err := h.media.Voice.ListStudios(ctx, client.NewMediaRequest(ctx, &voicev1.ListStudiosRequest{}))
	if err != nil {
		return nil, err
	}
	items := make([]api.VoiceStudio, 0, len(r.Msg.GetItems()))
	for _, st := range r.Msg.GetItems() {
		seasons := make([]api.VoiceSeasonCount, 0, len(st.GetSeasons()))
		for _, se := range st.GetSeasons() {
			seasons = append(seasons, api.VoiceSeasonCount{SeasonNo: int(se.GetSeason()), WorkCount: int(se.GetWorkCount()),
				WorkCountParts: voiceCountPartsOf(se.GetWorkCounts()), SeriesCount: int(se.GetSeriesCount())})
		}
		items = append(items, api.VoiceStudio{Studio: st.GetStudio(), WorkCount: int(st.GetWorkCount()),
			WorkCountParts: voiceCountPartsOf(st.GetWorkCounts()), SeriesCount: int(st.GetSeriesCount()), Seasons: seasons})
	}
	return api.ListVoiceStudios200JSONResponse{Items: items, NoStudio: api.VoiceStudioCount{
		WorkCount: int(r.Msg.GetNoStudioWorkCount()), WorkCountParts: voiceCountPartsOf(r.Msg.GetNoStudioWorkCounts()),
		SeriesCount: int(r.Msg.GetNoStudioSeriesCount())}}, nil
}

// voiceCountPartsOf 下游按类型拆开的件数 → 契约的计数段 (先后与量词见 shared.VoiceCountParts)。
func voiceCountPartsOf(items []*voicev1.VoiceTypeCount) []api.VoiceCountPart {
	counts := make(map[string]int, len(items))
	for _, x := range items {
		counts[x.GetVoiceType()] += int(x.GetCount())
	}
	return shared.VoiceCountParts(counts)
}

// ShuffleVoice GET /api/v2/browse/voice/shuffle —— 随机播放的播放队列 (一页)。
//
// ⭐ 作品怎么分、怎么排、seed、游标与作品集合的快照全在下游 (voice.Shuffle); 网关只做门禁、limit 收口与形状翻译,
// seed / cursor 原样转发 (对网关也不透明)。⛔ 门禁在取数之前 (与 ListVoice 同理)。
func (h *Handler) ShuffleVoice(ctx context.Context, req api.ShuffleVoiceRequestObject) (api.ShuffleVoiceResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	p := req.Params
	var cursor string
	if p.Cursor != nil {
		cursor = *p.Cursor
	}
	r, err := h.media.Voice.Shuffle(ctx, client.NewMediaRequest(ctx, &voicev1.ShuffleRequest{
		VoiceType: string(p.VoiceType), Seed: p.Seed, Cursor: cursor, Limit: int32(shared.ResolveLimit(p.Limit))}))
	if err != nil {
		return nil, err
	}
	m := r.Msg
	return api.ShuffleVoice200JSONResponse{
		Items:      shared.CardsFromVoice(m.GetItems()),
		NextCursor: shared.OptStr(m.GetNextCursor()),
		Seed:       m.GetSeed(),
	}, nil
}

// voiceScope 出品方 / 季筛选的下游形状。
type voiceScope struct {
	studio   string
	season   int32
	noStudio bool
}

// voiceScopeOf 把查询参数翻成下游字段。不传 = 零值 = 下游不加条件。
// ⭐ seasonNo < 1 在这里就挡掉 (契约的 minimum: 1; 下游的 0 表示「不过滤」, 传下去会被当成没给);
// studio 与 noStudio 同时给由下游判 (InvalidArgument, 执行方自己守门)。
func voiceScopeOf(studio *string, seasonNo *int, noStudio *bool) (voiceScope, error) {
	var sc voiceScope
	if studio != nil {
		sc.studio = *studio
	}
	if seasonNo != nil {
		if *seasonNo < 1 {
			return voiceScope{}, connect.NewError(connect.CodeInvalidArgument, errors.New("seasonNo 必须 ≥ 1"))
		}
		sc.season = int32(*seasonNo)
	}
	sc.noStudio = noStudio != nil && *noStudio
	return sc, nil
}

// voiceAuthorOf 作者筛选参数 → 下游字段。不传 = 空串 = 不过滤。
// ⭐ 给了却是空白 → 400: 下游把空串当成「不过滤」, 原样传下去会静默返回全量, 客户端看不出筛选没生效。
// 名字原样送下游 (拆名与匹配规则只在下游一处)。
func voiceAuthorOf(author *string) (string, error) {
	if author == nil {
		return "", nil
	}
	if strings.TrimSpace(*author) == "" {
		return "", shared.BadRequest("author 不能为空")
	}
	return *author, nil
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
	parts := voiceCountPartsOf(r.Msg.GetTotalCounts())
	return api.ListVoiceAuthorWorks200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(p.Limit, p.Cursor, len(cards))),
		Total:      &total,
		TotalParts: &parts,
	}), nil
}

// GetVoiceRelated GET /api/v2/browse/voice/{id}/related — 同题材。
//
// ⛔ 无"同作者" (要的是「这位作者的其它音声」时用 ListVoiceAuthorWorks, 它按拆开的名字匹配)。
// ⭐ 不出「同一系列」: 同系列各集由详情的 volumes 给 (与 uraanime / threed 一致), 两处都出就是同一排作品出现两次。
func (h *Handler) GetVoiceRelated(ctx context.Context, req api.GetVoiceRelatedRequestObject) (api.GetVoiceRelatedResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	id := req.Id
	self, err := h.media.Voice.GetByID(ctx, client.NewMediaRequest(ctx, &voicev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	tagIDs := self.Msg.GetDetail().GetTagIds()

	gs := []group{
		{
			key: "sameTags", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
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
