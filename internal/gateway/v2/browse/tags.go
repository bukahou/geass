package browse

import (
	"context"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// tagsDefaultLimit 片库按标签分段时默认取前几段。
//
// ⚠️ 10 是设计定的 (几十个标签全列出来这一页会长到没法用)。
// 实测各类型有 9–67 个标签, 所以 10 对大多数类型是"取最值得看的那批"。
const tagsDefaultLimit = 10

// tagsMaxLimit 契约上限 50。
const tagsMaxLimit = 50

// ListMediaTags GET /api/v2/browse/{mediaType}/tags —— 片库按标签分段的段头清单。
//
// ⭐ 与 by-facet / detail 同一个判据: mediaType 决定"查哪张表", 每个值对应
// 一条固定的下游 RPC, 是静态路由表 —— 表里没有 if。
//
// ⚠️ 两段扇出: 先拿 (tagId, count), 再去 tag 服务换名字。
// ⛔ 下游【只返回 id 与 count】是有意的 —— 名字在 tag 模块, 各媒体模块不碰它。
func (h *Handler) ListMediaTags(ctx context.Context, req api.ListMediaTagsRequestObject) (api.ListMediaTagsResponseObject, error) {
	// ⛔ 成人类型的门禁在这里 —— 与 by-facet 同一处判据表。
	// 标签清单本身就是信息: "库里有哪些题材的 av" 不该对无权者可见。
	if err := shared.RequireAdult(ctx, req.MediaType); err != nil {
		return nil, err
	}
	limit := shared.ClampLimit(req.Params.Limit, tagsDefaultLimit, tagsMaxLimit)

	// ⚠️ 只有 voice 认这个参数, 其余类型【静默忽略】(契约里写明了不报错) ——
	// 客户端把"音声/喊麦"与标签放在同一排互斥单选, 它对每个类型都带上同一套 query 更省事。
	var voiceType string
	if req.Params.VoiceType != nil {
		voiceType = string(*req.Params.VoiceType)
	}

	counts, err := h.fetchTagCounts(ctx, req.MediaType, limit, voiceType)
	if err != nil {
		return nil, err
	}
	if len(counts) == 0 {
		return api.ListMediaTags200JSONResponse{Items: []api.TagCount{}}, nil
	}

	ids := make([]int64, 0, len(counts))
	for _, c := range counts {
		ids = append(ids, c.id)
	}
	names := h.tagNamesByID(ctx, ids)

	items := make([]api.TagCount, 0, len(counts))
	for _, c := range counts {
		// ⚠️ 取不到名字时【仍然给出这一项】(name 为空串) 而不是丢掉 ——
		// 丢掉会让"前 10 段"变成 9 段且没有任何症状。契约里写明了客户端应跳过空名段。
		items = append(items, api.TagCount{Id: c.id, Name: names[c.id], Count: c.n, ImageUrl: shared.OptStr(c.image)})
	}
	return api.ListMediaTags200JSONResponse{Items: items}, nil
}

// tagCount 是网关内部的中间形状 (下游各类型的 TagCount 是不同的 Go 类型)。
// image 是配图完整 URL (规则在各下游, 见契约 TagCount.imageUrl); voice 不给; 空串 = 省略。
type tagCount struct {
	id    int64
	n     int
	image string
}

// fetchTagCounts 是那张静态路由表。
//
// ⚠️ voiceType 只在 voice 这一支被用到 —— 其余分支拿到它也不看, 这是刻意的:
// 契约承诺"其余类型忽略本参数且不报错"。
func (h *Handler) fetchTagCounts(ctx context.Context, mt api.MediaType, limit int32, voiceType string) ([]tagCount, error) {
	m := h.media
	//mediatype:except album song -- 音乐没有标签
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListUsedTagCounts(ctx, client.NewMediaRequest(ctx, &animev1.ListUsedTagCountsRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		out := make([]tagCount, 0, len(r.Msg.GetItems()))
		for _, x := range r.Msg.GetItems() {
			out = append(out, tagCount{id: x.GetTagId(), n: int(x.GetCount()), image: x.GetImageUrl()})
		}
		return out, nil
	case api.MediaTypeMovie:
		r, err := m.Movie.ListUsedTagCounts(ctx, client.NewMediaRequest(ctx, &moviev1.ListUsedTagCountsRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		out := make([]tagCount, 0, len(r.Msg.GetItems()))
		for _, x := range r.Msg.GetItems() {
			out = append(out, tagCount{id: x.GetTagId(), n: int(x.GetCount()), image: x.GetImageUrl()})
		}
		return out, nil
	case api.MediaTypeDrama:
		r, err := m.Drama.ListUsedTagCounts(ctx, client.NewMediaRequest(ctx, &dramav1.ListUsedTagCountsRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		out := make([]tagCount, 0, len(r.Msg.GetItems()))
		for _, x := range r.Msg.GetItems() {
			out = append(out, tagCount{id: x.GetTagId(), n: int(x.GetCount()), image: x.GetImageUrl()})
		}
		return out, nil
	case api.MediaTypeAv:
		r, err := m.Av.ListUsedTagCounts(ctx, client.NewMediaRequest(ctx, &avv1.ListUsedTagCountsRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		out := make([]tagCount, 0, len(r.Msg.GetItems()))
		for _, x := range r.Msg.GetItems() {
			out = append(out, tagCount{id: x.GetTagId(), n: int(x.GetCount()), image: x.GetImageUrl()})
		}
		return out, nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.ListUsedTagCounts(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListUsedTagCountsRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		out := make([]tagCount, 0, len(r.Msg.GetItems()))
		for _, x := range r.Msg.GetItems() {
			out = append(out, tagCount{id: x.GetTagId(), n: int(x.GetCount()), image: x.GetImageUrl()})
		}
		return out, nil
	case api.MediaTypeThreed:
		r, err := m.Threed.ListUsedTagCounts(ctx, client.NewMediaRequest(ctx, &threedv1.ListUsedTagCountsRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		out := make([]tagCount, 0, len(r.Msg.GetItems()))
		for _, x := range r.Msg.GetItems() {
			out = append(out, tagCount{id: x.GetTagId(), n: int(x.GetCount()), image: x.GetImageUrl()})
		}
		return out, nil
	case api.MediaTypeClip:
		r, err := m.Clip.ListUsedTagCounts(ctx, client.NewMediaRequest(ctx, &clipv1.ListUsedTagCountsRequest{Limit: limit}))
		if err != nil {
			return nil, err
		}
		out := make([]tagCount, 0, len(r.Msg.GetItems()))
		for _, x := range r.Msg.GetItems() {
			out = append(out, tagCount{id: x.GetTagId(), n: int(x.GetCount()), image: x.GetImageUrl()})
		}
		return out, nil
	case api.MediaTypeVoice:
		r, err := m.Voice.ListUsedTagCounts(ctx, client.NewMediaRequest(ctx,
			&voicev1.ListUsedTagCountsRequest{Limit: limit, VoiceType: voiceType}))
		if err != nil {
			return nil, err
		}
		out := make([]tagCount, 0, len(r.Msg.GetItems()))
		for _, x := range r.Msg.GetItems() {
			out = append(out, tagCount{id: x.GetTagId(), n: int(x.GetCount())})
		}
		return out, nil
	}
	// ⚠️ album / track 没有标签表 —— 返回 400 而不是空列表:
	// 空列表会让客户端以为"这个类型确实没有标签", 而实际是它根本没有这个维度。
	return nil, connect.NewError(connect.CodeInvalidArgument,
		errTagsUnsupported(mt))
}

// tagNamesByID 把 tagIDs 换成 id → 名字。
//
// ⚠️ 取不到时返回空 map 而不是报错 —— 段头没有名字比整页打不开轻。
func (h *Handler) tagNamesByID(ctx context.Context, ids []int64) map[int64]string {
	out := map[int64]string{}
	resp, err := h.media.Tag.ListByIDs(ctx, client.NewMediaRequest(ctx, &tagv1.ListByIDsRequest{Ids: ids}))
	if err != nil {
		shared.LogDegraded(ctx, "browse.tags.names", err, "count", len(ids))
		return out
	}
	for _, t := range resp.Msg.GetItems() {
		out[t.GetId()] = t.GetName()
	}
	return out
}
