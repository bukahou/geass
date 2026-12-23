package browse

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// BrowseByFacet GET /api/v2/browse/by-facet — 点"同一工作室 WHITE FOX"跳到该维度全部作品。
//
// # ⭐ 为什么这一个端点吃所有 facet 不违反"一 URL 一操作"
//
// 硬规则禁的是"根据输入决定【做什么】"。这里 (mediaType, field) 决定的是
// "用哪个索引查同一张表" —— 每个组合对应【一条固定的】下游 RPC,
// 是一张静态的路由表, 不是运行时的业务分支。
//
// ⚠️ 判据: 这张表是【全静态】的 —— 表里没有 if, 没有"看看 value 长什么样再决定"。
// 一旦有人想在这里加 "if value 含逗号则改调另一个 RPC", 那就变成分发了, 必须拆端点。
//
// ⚠️ 若 review 仍认为这是分发, 退路是按 field 拆成 10 个端点 (契约里已注明)。
func (h *Handler) BrowseByFacet(ctx context.Context, req api.BrowseByFacetRequestObject) (api.BrowseByFacetResponseObject, error) {
	p := req.Params

	// ⛔⛔ 成人门禁必须在【这里】做, 网关的 REST_ROLE_PREFIXES 够不着它。
	//
	// 那张表是按【路径前缀】判的, 而本端点把 mediaType 放在【查询参数】里 ——
	// /api/v2/browse/by-facet?mediaType=av 的路径与 mediaType=anime 完全相同。
	// ⚠️ 八个 related 端点没有这个问题 (/api/v2/browse/av/{id}/related 前缀命中),
	// 唯独这一个"维度写在参数里"的端点必须自己判。
	// ⛔ 删掉这段的后果是: 任何登录用户都能列出全部 av —— 而路径看起来人畜无害。
	if err := shared.RequireAdult(ctx, p.MediaType); err != nil {
		return nil, err
	}

	page, size := shared.PageParams(p.Limit, p.Cursor)

	group, err := albumGroupOf(p.MediaType, p.AlbumGroup)
	if err != nil {
		return nil, err
	}
	// ⚠️ 下游只有「按歌手取专辑」能分组; 专辑按分类带了 albumGroup 也返回 400,
	// ⛔ 不当作没带 (那样返回的是不分组的结果)。
	if group != noAlbumGroup && p.Field != api.FacetFieldArtist {
		return nil, shared.BadRequest("albumGroup 只支持按歌手 (field=artist) 筛选专辑")
	}

	tags, err := facetTagFilter(p.MediaType, p.Tag)
	if err != nil {
		return nil, err
	}

	cards, err := h.fetchFacet(ctx, p.MediaType, p.Field, p.Value, tags, group, page, size)
	if err != nil {
		return nil, err
	}
	return api.BrowseByFacet200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(p.Limit, p.Cursor, len(cards))),
	}), nil
}

// fetchFacet 是那张静态路由表。
//
// ⚠️ 不支持的 (mediaType, field) 组合返回 400 而不是空列表 ——
// 空列表会让客户端以为"这个维度确实没有作品", 而实际是这个组合根本不存在。
// ⭐ 「支持哪些组合」以 shared.FacetSupported 那张表为准 (详情页决定哪些可点也读它);
// 下面每个 case 与表一一对应, 由 facet_support_test 守着。
// group 只有 album + artist 用到 (按 album_type 分组), 其余分支不看它。
// tags 是可选的题材组合筛选 (只有私密类型会非空, 见 facetTagFilter), 原样交给各分支下游的 tag_ids;
// tag 维度把它并进 value 的那组 id (同一个 AND)。
func (h *Handler) fetchFacet(ctx context.Context, mt api.MediaType, f api.FacetField, v string, tags []int64, group musicv1.AlbumGroup, page, size int32) ([]api.MediaCard, error) {
	if !shared.FacetSupported(mt, f) {
		return nil, errFacetUnsupported(mt, f)
	}
	m := h.media
	//mediatype:except song -- 歌曲没有可跳的维度
	switch {
	// ---- anime ----
	case mt == api.MediaTypeAnime && f == api.FacetFieldStudio:
		r, err := m.Anime.ListByStudio(ctx, client.NewMediaRequest(ctx, &animev1.ListByStudioRequest{Studio: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAnime && f == api.FacetFieldSeason:
		// ⚠️ value 是下游那种中文季度串 ("2026夏") —— RelatedGroup 原样给出、
		// 客户端原样带回。⛔ 网关不做 year+season → 串 的拼装:
		// 那个格式是下游的实现细节, 拼错了会静默查不到 (而不是报错)。
		r, err := m.Anime.ListBySeason(ctx, client.NewMediaRequest(ctx, &animev1.ListBySeasonRequest{Season: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAnime && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Anime.ListByTags(ctx, client.NewMediaRequest(ctx, &animev1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })

	// ---- movie ----
	case mt == api.MediaTypeMovie && f == api.FacetFieldActor:
		r, err := m.Movie.ListByActor(ctx, client.NewMediaRequest(ctx, &moviev1.ListByActorRequest{Actor: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeMovie && f == api.FacetFieldDirector:
		r, err := m.Movie.ListByDirector(ctx, client.NewMediaRequest(ctx, &moviev1.ListByDirectorRequest{Director: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeMovie && f == api.FacetFieldCountry:
		r, err := m.Movie.ListByCountry(ctx, client.NewMediaRequest(ctx, &moviev1.ListByCountryRequest{Country: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeMovie && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Movie.ListByTags(ctx, client.NewMediaRequest(ctx, &moviev1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })

	// ---- drama ----
	case mt == api.MediaTypeDrama && f == api.FacetFieldCountry:
		r, err := m.Drama.ListByCountry(ctx, client.NewMediaRequest(ctx, &dramav1.ListByCountryRequest{Country: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeDrama && f == api.FacetFieldTag:
		ids, err := tagIDs(v)
		if err != nil {
			return nil, err
		}
		r, err := m.Drama.ListByTags(ctx, client.NewMediaRequest(ctx, &dramav1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) })

	// ---- av ----
	case mt == api.MediaTypeAv && f == api.FacetFieldActress:
		r, err := m.Av.ListByActress(ctx, client.NewMediaRequest(ctx, &avv1.ListByActressRequest{Actress: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAv && f == api.FacetFieldMaker:
		r, err := m.Av.ListByMaker(ctx, client.NewMediaRequest(ctx, &avv1.ListByMakerRequest{Maker: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAv && f == api.FacetFieldSeries:
		// ⭐ 精确匹配, 发行日正序 (av 没有卷号), 由下游排好
		r, err := m.Av.ListBySeries(ctx, client.NewMediaRequest(ctx, &avv1.ListBySeriesRequest{Series: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAv && f == api.FacetFieldLabel:
		// ⭐ 按字节精确匹配 (区分大小写), 与排名的计数同一个「相等」, 由下游判
		r, err := m.Av.ListByLabel(ctx, client.NewMediaRequest(ctx, &avv1.ListByLabelRequest{Label: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAv && f == api.FacetFieldTag:
		ids, err := tagIDsWith(v, tags)
		if err != nil {
			return nil, err
		}
		r, err := m.Av.ListByTags(ctx, client.NewMediaRequest(ctx, &avv1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })

	// ---- uraanime ----
	case mt == api.MediaTypeUraanime && f == api.FacetFieldSeries:
		// ⭐ 卷号正序 (无卷号的排最后), 由下游排好
		r, err := m.UraAnime.ListBySeries(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListBySeriesRequest{Series: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeUraanime && f == api.FacetFieldMaker:
		r, err := m.UraAnime.ListByMaker(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByMakerRequest{Maker: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeUraanime && f == api.FacetFieldLabel:
		r, err := m.UraAnime.ListByLabel(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByLabelRequest{Label: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeUraanime && f == api.FacetFieldTag:
		ids, err := tagIDsWith(v, tags)
		if err != nil {
			return nil, err
		}
		r, err := m.UraAnime.ListByTags(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })

	// ---- threed ----
	case mt == api.MediaTypeThreed && f == api.FacetFieldStudio:
		r, err := m.Threed.ListByStudio(ctx, client.NewMediaRequest(ctx, &threedv1.ListByStudioRequest{Studio: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromThreed(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeThreed && f == api.FacetFieldSeries:
		// ⭐ 系列内按卷号升序 (前編在前), 由下游排好
		r, err := m.Threed.ListBySeries(ctx, client.NewMediaRequest(ctx, &threedv1.ListBySeriesRequest{Series: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromThreed(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeThreed && f == api.FacetFieldTag:
		ids, err := tagIDsWith(v, tags)
		if err != nil {
			return nil, err
		}
		r, err := m.Threed.ListByTags(ctx, client.NewMediaRequest(ctx, &threedv1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromThreed(r.Msg.GetPage().GetItems()) })

	// ---- clip ----
	case mt == api.MediaTypeClip && f == api.FacetFieldActor:
		r, err := m.Clip.ListByActor(ctx, client.NewMediaRequest(ctx, &clipv1.ListByActorRequest{Actor: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromClip(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeClip && f == api.FacetFieldTag:
		ids, err := tagIDsWith(v, tags)
		if err != nil {
			return nil, err
		}
		r, err := m.Clip.ListByTags(ctx, client.NewMediaRequest(ctx, &clipv1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromClip(r.Msg.GetPage().GetItems()) })

	// ---- voice ----
	// ⚠️ series 是【精确匹配】(下游 series = ?), 与里番的 LIKE 不同: 系列名是从文件名
	// 解析出的完整串, 子串匹配会把「女友的露出和调教」与「…第七部」混成一个系列。
	case mt == api.MediaTypeVoice && f == api.FacetFieldSeries:
		r, err := m.Voice.ListBySeries(ctx, client.NewMediaRequest(ctx, &voicev1.ListBySeriesRequest{Series: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromVoice(r.Msg.GetPage().GetItems()) })
	// ⭐ author 是「、」拼接的多人串, 下游按拆开后的整名精确匹配 (不会命中名字相近的另一个人)。
	case mt == api.MediaTypeVoice && f == api.FacetFieldAuthor:
		r, err := m.Voice.ListByAuthor(ctx, client.NewMediaRequest(ctx, &voicev1.ListByAuthorRequest{Author: v, TagIds: tags, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromVoice(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeVoice && f == api.FacetFieldTag:
		ids, err := tagIDsWith(v, tags)
		if err != nil {
			return nil, err
		}
		r, err := m.Voice.ListByTags(ctx, client.NewMediaRequest(ctx, &voicev1.ListByTagsRequest{TagIds: ids, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromVoice(r.Msg.GetPage().GetItems()) })

	// ---- album ----
	// ⚠️ value 是【主歌手本名】(详情的 facet 给的就是它), ⛔ 不是 artist_display ——
	// 后者是「许嵩 & 黄龄」, 拿它查会返回 200 + 空列表, 零报错。
	case mt == api.MediaTypeAlbum && f == api.FacetFieldArtist:
		r, err := m.Music.ListAlbumsByArtist(ctx, client.NewMediaRequest(ctx, &musicv1.ListAlbumsByArtistRequest{Artist: v, Group: group, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()) })
	case mt == api.MediaTypeAlbum && f == api.FacetFieldCategory:
		r, err := m.Music.ListAlbumsByCategory(ctx, client.NewMediaRequest(ctx, &musicv1.ListAlbumsByCategoryRequest{Category: v, Page: page, PageSize: size}))
		return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()) })
	}
	return nil, errFacetUnsupported(mt, f)
}

// errFacetUnsupported by-facet 不支持这个组合 (400)。
func errFacetUnsupported(mt api.MediaType, f api.FacetField) error {
	return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("不支持的筛选维度: %s 没有 %s", mt, f))
}

// cardsOrErr 把 "先判 err 再取值" 收成一句, 避免每个 case 重复四行。
func cardsOrErr(err error, get func() []api.MediaCard) ([]api.MediaCard, error) {
	if err != nil {
		return nil, err
	}
	return get(), nil
}

// maxFacetTags 单次 by-facet 最多接受几个 tag id。
//
// 实测单部作品的 tag 数上限是 10 (anime), 其余类型 ≤ 7 ⇒ 20 留了一倍余量。
// ⛔ 不设上限的话, 一个 200 字符的 value 能塞进 ~25 个 id 全进 SQL 的 IN 子句;
// 而 AND 语义下, 超过任何作品实际 tag 数的查询【必然空集】—— 白跑一次关联查询。
const maxFacetTags = 20

// tagIDs 把 facet 的 value 解析成 tag id 列表, 多个用逗号分隔 ("1,5,14")。
//
// tag 维度的 value 是 id (数字), 不是名字 —— 名字会重、会改, id 不会。
// 客户端从 Facet.Value 拿到的就是拼好的 id 串, 原样带回即可 (⛔ 不用自己拼)。
//
// # ⭐ 为什么吃多个 id 【不】违反本文件顶部那条硬规则
//
// 那条规则禁的是"看看 value 长什么样, 然后【改调另一个 RPC】"。
// 这里不存在那件事: 七个 tag 分支【全部】调同一个 ListByTags, 而它的入参
// 本来就是 []int64 —— 单 tag 只是 len==1 的特例。
// ⇒ 路由表 (mediaType, tag) → ListByTags 【一个字都没变, 仍是全静态的】,
//
//	变的只是【参数解析器】, 而它本来就在做 string → []int64 这件事。
//
// # ⚠️ 去重不是洁癖, 是防一个静默失败
//
// 下游的 AND 语义是 HAVING COUNT(DISTINCT tag_id) = len(tagIDs)。
// 传 "1,1" 的话 len==2 而 DISTINCT 最多到 1 ⇒ 条件【永远不可能成立】,
// 结果是安静地返回空集, 没有任何报错。⇒ 在入口去掉重复。
func tagIDs(v string) ([]int64, error) {
	parts := strings.Split(v, ",")
	if len(parts) > maxFacetTags {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("标签最多 %d 个, 收到 %d 个", maxFacetTags, len(parts)))
	}
	ids := make([]int64, 0, len(parts))
	seen := make(map[int64]struct{}, len(parts))
	for _, p := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument,
				fmt.Errorf("标签参数应为数字 id, 多个用逗号分隔: %s", v))
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

// facetTagFilter 解析 by-facet 的可选题材筛选 (tag 参数, 写法与 field=tag 的 value 相同)。
//
// ⛔ 只有私密类型支持: 公开类型的 ListBy<维度> 下游没有这个条件, 传了就 400 ——
// 当作没带会返回不加筛选的结果, 客户端看不出筛选没生效。
func facetTagFilter(mt api.MediaType, raw *string) ([]int64, error) {
	if raw == nil {
		return nil, nil
	}
	if !shared.IsAdultType(mt) {
		return nil, shared.BadRequest("tag 组合筛选只支持私密类型 (av / uraanime / threed / clip / voice)")
	}
	return tagIDs(*raw)
}

// tagIDsWith field=tag 时把 value 的 id 与组合筛选的 id 并成一组 (去重, 同一个 AND; 上限照 maxFacetTags)。
func tagIDsWith(v string, extra []int64) ([]int64, error) {
	ids, err := tagIDs(v)
	if err != nil || len(extra) == 0 {
		return ids, err
	}
	seen := make(map[int64]bool, len(ids)+len(extra))
	for _, id := range ids {
		seen[id] = true
	}
	for _, id := range extra {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) > maxFacetTags {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("标签最多 %d 个, 收到 %d 个", maxFacetTags, len(ids)))
	}
	return ids, nil
}

// errTagsUnsupported 该类型没有标签维度。
func errTagsUnsupported(mt api.MediaType) error {
	return fmt.Errorf("%s 没有标签维度", mt)
}
