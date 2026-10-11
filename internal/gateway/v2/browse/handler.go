package browse

import (
	"context"

	libraryv1connect "github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// Handler 实现 v2 StrictServerInterface 的 browse 子集。
type Handler struct {
	media *client.MediaClients
	// lib 供片库目录填"我在追几部 / 几部有更新"。
	// ⚠️ 可为 nil (单测) —— 那时这两个数字省略, 目录照常返回。
	lib libraryv1connect.LibraryServiceClient
}

// NewHandler 构造 browse BFF handler。
func NewHandler(media *client.MediaClients, lib libraryv1connect.LibraryServiceClient) *Handler {
	return &Handler{media: media, lib: lib}
}

// relatedPage 是 related 各组的取数页大小 —— 多取一点以便剔除自身后仍够 relatedMax。
const relatedPage = relatedMax + 1

// tagNames 把 tagIDs 换成名字, 供组的 value 展示 ("异世界 · 轮回")。
// 取不到名字不算错误: 组照出, value 退化成空 —— 客户端仍能点 facet 跳转。
func (h *Handler) tagNames(ctx context.Context, ids []int64) []string {
	if len(ids) == 0 {
		return nil
	}
	resp, err := h.media.Tag.ListByIDs(ctx, client.NewMediaRequest(ctx, &tagv1.ListByIDsRequest{Ids: ids}))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(resp.Msg.GetItems()))
	for _, t := range resp.Msg.GetItems() {
		if n := t.GetName(); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// ===== anime =====

// GetAnimeRelated GET /api/v2/browse/anime/{id}/related — 同工作室 / 同题材。
//
// ⛔ 无"同导演": 实测 105 部有 88 个导演 (平均 1.2 部), 点进去几乎只有自己。
func (h *Handler) GetAnimeRelated(ctx context.Context, req api.GetAnimeRelatedRequestObject) (api.GetAnimeRelatedResponseObject, error) {
	id := req.Id
	self, err := h.media.Anime.GetByID(ctx, client.NewMediaRequest(ctx, &animev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	d := self.Msg.GetDetail()
	studio := d.GetAnime().GetStudio()
	season := d.GetAnime().GetSeason()
	tagIDs := d.GetTagIds()

	gs := []group{
		{
			key: "sameSeason", label: "同一季度", value: season,
			field: api.FacetFieldSeason, typ: api.MediaTypeAnime,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if season == "" {
					return nil, nil
				}
				r, err := h.media.Anime.ListBySeason(ctx, client.NewMediaRequest(ctx,
					&animev1.ListBySeasonRequest{Season: season, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromAnime(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameStudio", label: "同一工作室", value: studio,
			field: api.FacetFieldStudio, typ: api.MediaTypeAnime,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Anime.ListByStudio(ctx, client.NewMediaRequest(ctx,
					&animev1.ListByStudioRequest{Studio: studio, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromAnime(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameTags", label: "同题材", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
			field: api.FacetFieldTag, typ: api.MediaTypeAnime, values: int64sToStrs(tagIDs),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if len(tagIDs) == 0 {
					return nil, nil
				}
				r, err := h.media.Anime.ListByTags(ctx, client.NewMediaRequest(ctx,
					&animev1.ListByTagsRequest{TagIds: tagIDs, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromAnime(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	// tags 组的 value 可能为空(取不到名字), 但只要有 tagIDs 就该出组 —— 用 values 兜底。
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetAnimeRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}

// ===== movie =====

// GetMovieRelated GET /api/v2/browse/movie/{id}/related — 同主演 / 同导演 / 同题材 / 同国家。
//
// ⚠️ actors 实测 56/56 全是逗号多值串, 取第一个 = 主演 (与海报署名顺序一致)。
func (h *Handler) GetMovieRelated(ctx context.Context, req api.GetMovieRelatedRequestObject) (api.GetMovieRelatedResponseObject, error) {
	id := req.Id
	self, err := h.media.Movie.GetByID(ctx, client.NewMediaRequest(ctx, &moviev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	d := self.Msg.GetDetail()
	m := d.GetMovie()
	actor, director, country := firstOf(m.GetActors()), firstOf(m.GetDirector()), m.GetCountry()
	tagIDs := d.GetTagIds()

	gs := []group{
		{
			key: "sameActor", label: "同一主演", value: actor,
			field: api.FacetFieldActor, typ: api.MediaTypeMovie, values: splitAll(m.GetActors()),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Movie.ListByActor(ctx, client.NewMediaRequest(ctx,
					&moviev1.ListByActorRequest{Actor: actor, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromMovie(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameDirector", label: "同一导演", value: director,
			field: api.FacetFieldDirector, typ: api.MediaTypeMovie,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Movie.ListByDirector(ctx, client.NewMediaRequest(ctx,
					&moviev1.ListByDirectorRequest{Director: director, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromMovie(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameTags", label: "同题材", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
			field: api.FacetFieldTag, typ: api.MediaTypeMovie, values: int64sToStrs(tagIDs),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if len(tagIDs) == 0 {
					return nil, nil
				}
				r, err := h.media.Movie.ListByTags(ctx, client.NewMediaRequest(ctx,
					&moviev1.ListByTagsRequest{TagIds: tagIDs, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromMovie(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameCountry", label: "同一国家", value: country,
			field: api.FacetFieldCountry, typ: api.MediaTypeMovie,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Movie.ListByCountry(ctx, client.NewMediaRequest(ctx,
					&moviev1.ListByCountryRequest{Country: country, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromMovie(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetMovieRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}

// ===== drama =====

// GetDramaRelated GET /api/v2/browse/drama/{id}/related — 同国家 / 同题材。
//
// ⛔ 无"同主演 / 同导演": 站内仅 4 部剧、3 个导演, 样本太小且下游无 RPC。
func (h *Handler) GetDramaRelated(ctx context.Context, req api.GetDramaRelatedRequestObject) (api.GetDramaRelatedResponseObject, error) {
	id := req.Id
	self, err := h.media.Drama.GetByID(ctx, client.NewMediaRequest(ctx, &dramav1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	d := self.Msg.GetDetail()
	country := d.GetDrama().GetCountry()
	tagIDs := d.GetTagIds()

	gs := []group{
		{
			key: "sameCountry", label: "同一国家", value: country,
			field: api.FacetFieldCountry, typ: api.MediaTypeDrama,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Drama.ListByCountry(ctx, client.NewMediaRequest(ctx,
					&dramav1.ListByCountryRequest{Country: country, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromDrama(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameTags", label: "同题材", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
			field: api.FacetFieldTag, typ: api.MediaTypeDrama, values: int64sToStrs(tagIDs),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if len(tagIDs) == 0 {
					return nil, nil
				}
				r, err := h.media.Drama.ListByTags(ctx, client.NewMediaRequest(ctx,
					&dramav1.ListByTagsRequest{TagIds: tagIDs, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromDrama(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetDramaRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}

// ===== av =====

// GetAvRelated GET /api/v2/browse/av/{id}/related — 同女优 / 同片商 / 同题材。
//
// ⛔ 无"同系列": 实测 62 部有 series 值却分布在 61 个系列里 (平均 1.0),
// 该字段在站内实际是"作品别名"而非系列, 做成维度只会得到空列表。
func (h *Handler) GetAvRelated(ctx context.Context, req api.GetAvRelatedRequestObject) (api.GetAvRelatedResponseObject, error) {
	id := req.Id
	self, err := h.media.Av.GetByID(ctx, client.NewMediaRequest(ctx, &avv1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	d := self.Msg.GetDetail()
	a := d.GetAv()
	actress, maker := firstOf(a.GetActress()), a.GetMaker()
	tagIDs := d.GetTagIds()

	gs := []group{
		{
			key: "sameActress", label: "同一演员", value: actress,
			field: api.FacetFieldActress, typ: api.MediaTypeAv, values: splitAll(a.GetActress()),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Av.ListByActress(ctx, client.NewMediaRequest(ctx,
					&avv1.ListByActressRequest{Actress: actress, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromAV(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameMaker", label: "同一片商", value: maker,
			field: api.FacetFieldMaker, typ: api.MediaTypeAv,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Av.ListByMaker(ctx, client.NewMediaRequest(ctx,
					&avv1.ListByMakerRequest{Maker: maker, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromAV(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameTags", label: "同题材", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
			field: api.FacetFieldTag, typ: api.MediaTypeAv, values: int64sToStrs(tagIDs),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if len(tagIDs) == 0 {
					return nil, nil
				}
				r, err := h.media.Av.ListByTags(ctx, client.NewMediaRequest(ctx,
					&avv1.ListByTagsRequest{TagIds: tagIDs, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromAV(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetAvRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}

// ===== uraanime =====

// GetUraanimeRelated GET /api/v2/browse/uraanime/{id}/related — 同系列 / 同工作室 / 同题材。
//
// ⚠️ 标签覆盖仅 76/186 —— 110 部没有 sameTags 组 (整组省略, 见 buildGroups)。
func (h *Handler) GetUraanimeRelated(ctx context.Context, req api.GetUraanimeRelatedRequestObject) (api.GetUraanimeRelatedResponseObject, error) {
	id := req.Id
	self, err := h.media.UraAnime.GetByID(ctx, client.NewMediaRequest(ctx, &uraanimev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	d := self.Msg.GetDetail()
	u := d.GetUraAnime()
	series, maker := u.GetSeries(), u.GetMaker()
	tagIDs := d.GetTagIds()

	gs := []group{
		{
			key: "sameSeries", label: "同一系列", value: series,
			field: api.FacetFieldSeries, typ: api.MediaTypeUraanime,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.UraAnime.ListBySeries(ctx, client.NewMediaRequest(ctx,
					&uraanimev1.ListBySeriesRequest{Series: series, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			// ⭐ 2026-09-12 由 sameStudio 改为 sameMaker, 与 av 那一组对齐
			// (av 早就是 sameMaker/「同一片商」) —— 里番这一列装的一直是发行商。
			key: "sameMaker", label: "同一片商", value: maker,
			field: api.FacetFieldMaker, typ: api.MediaTypeUraanime,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.UraAnime.ListByMaker(ctx, client.NewMediaRequest(ctx,
					&uraanimev1.ListByMakerRequest{Maker: maker, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameTags", label: "同题材", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
			field: api.FacetFieldTag, typ: api.MediaTypeUraanime, values: int64sToStrs(tagIDs),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if len(tagIDs) == 0 {
					return nil, nil
				}
				r, err := h.media.UraAnime.ListByTags(ctx, client.NewMediaRequest(ctx,
					&uraanimev1.ListByTagsRequest{TagIds: tagIDs, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetUraanimeRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}

// ===== threed =====

// GetThreedRelated GET /api/v2/browse/threed/{id}/related — 同系列 / 同社团 / 同题材。
//
// ⭐ 2026-10-05 起 studio 全量有值 (网友作品写作者名), 下游补了 ListByStudio / ListBySeries。
// 顺序: 同系列 (前後編, 最相关) → 同社团 → 同题材。
func (h *Handler) GetThreedRelated(ctx context.Context, req api.GetThreedRelatedRequestObject) (api.GetThreedRelatedResponseObject, error) {
	id := req.Id
	self, err := h.media.Threed.GetByID(ctx, client.NewMediaRequest(ctx, &threedv1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	d := self.Msg.GetDetail()
	tagIDs := d.GetTagIds()
	series, studio := d.GetThreed().GetSeries(), d.GetThreed().GetStudio()

	gs := []group{
		{
			key: "sameSeries", label: "同一系列", value: series,
			field: api.FacetFieldSeries, typ: api.MediaTypeThreed,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Threed.ListBySeries(ctx, client.NewMediaRequest(ctx,
					&threedv1.ListBySeriesRequest{Series: series, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromThreed(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameStudio", label: "同一社团", value: studio,
			field: api.FacetFieldStudio, typ: api.MediaTypeThreed,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Threed.ListByStudio(ctx, client.NewMediaRequest(ctx,
					&threedv1.ListByStudioRequest{Studio: studio, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromThreed(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameTags", label: "同题材", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
			field: api.FacetFieldTag, typ: api.MediaTypeThreed, values: int64sToStrs(tagIDs),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if len(tagIDs) == 0 {
					return nil, nil
				}
				r, err := h.media.Threed.ListByTags(ctx, client.NewMediaRequest(ctx,
					&threedv1.ListByTagsRequest{TagIds: tagIDs, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromThreed(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetThreedRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}

// ===== clip =====

// GetClipRelated GET /api/v2/browse/clip/{id}/related — 同题材。
//
// ⛔ 无"同片商": maker 实测填充 0/50, 该维度不可用。
//
// ⛔⛔ 无"同演员": 2026-09-09 实测 actors 填充 50/50 【但只有一个取值】
// (全部 50 部是同一个人)。⇒ 这一组会返回【整个分类】——
// 那与"平均 1.2 部所以点进去只有自己"是同一个病的两个极端:
// 一个什么都不给, 一个什么都给, 都不构成"相关"。
// ⚠️ 上一版实现了它 (v1 有 listClipByActor 这个端点, 我照着做了),
// 是本次量分布才发现的 —— ⛔ 端点存在不等于维度可用。
func (h *Handler) GetClipRelated(ctx context.Context, req api.GetClipRelatedRequestObject) (api.GetClipRelatedResponseObject, error) {
	id := req.Id
	self, err := h.media.Clip.GetByID(ctx, client.NewMediaRequest(ctx, &clipv1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	d := self.Msg.GetDetail()
	tagIDs := d.GetTagIds()

	gs := []group{
		{
			key: "sameTags", label: "同题材", value: tagLabel(h.tagNames(ctx, tagIDs), len(tagIDs)),
			field: api.FacetFieldTag, typ: api.MediaTypeClip, values: int64sToStrs(tagIDs),
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				if len(tagIDs) == 0 {
					return nil, nil
				}
				r, err := h.media.Clip.ListByTags(ctx, client.NewMediaRequest(ctx,
					&clipv1.ListByTagsRequest{TagIds: tagIDs, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromClip(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetClipRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}

// ===== album =====

// GetAlbumRelated GET /api/v2/browse/album/{id}/related — 同歌手 / 同分类。
func (h *Handler) GetAlbumRelated(ctx context.Context, req api.GetAlbumRelatedRequestObject) (api.GetAlbumRelatedResponseObject, error) {
	id := req.Id
	self, err := h.media.Music.GetAlbum(ctx, client.NewMediaRequest(ctx, &musicv1.GetAlbumRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	a := self.Msg.GetAlbum()
	// ⚠️ 用主歌手本名跳转, ⛔ 不是 artist_display —— 见 facet.go 里那条注释。
	artist, category := a.GetPrimaryArtistName(), a.GetCategory()

	gs := []group{
		{
			key: "sameArtist", label: "同一歌手", value: artist,
			field: api.FacetFieldArtist, typ: api.MediaTypeAlbum,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Music.ListAlbumsByArtist(ctx, client.NewMediaRequest(ctx,
					&musicv1.ListAlbumsByArtistRequest{Artist: artist, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()), nil
			},
		},
		{
			key: "sameCategory", label: "同一分类", value: category,
			field: api.FacetFieldCategory, typ: api.MediaTypeAlbum,
			fetch: func(ctx context.Context) ([]api.MediaCard, error) {
				r, err := h.media.Music.ListAlbumsByCategory(ctx, client.NewMediaRequest(ctx,
					&musicv1.ListAlbumsByCategoryRequest{Category: category, Page: 1, PageSize: relatedPage}))
				if err != nil {
					return nil, err
				}
				return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()), nil
			},
		},
	}
	out, err := buildGroups(ctx, id, gs)
	if err != nil {
		return nil, err
	}
	return api.GetAlbumRelated200JSONResponse{RelatedJSONResponse: api.RelatedJSONResponse(out)}, nil
}

// int64sToStrs 把 tagIDs 转成字符串数组, 供 Facet.Values 带出。
func int64sToStrs(ids []int64) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, itoa64(id))
	}
	return out
}
