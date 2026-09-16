package browse

import (
	"context"
	"strings"
	"sync"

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

// searchDefaultLimit 每组默认给几条。
const searchDefaultLimit = 5

// searchOrder 是分组的固定展示顺序。
//
// ⚠️ 固定顺序而不是"按结果多少排" —— 用户对 tab 位置有肌肉记忆,
// 让它随每次搜索结果跳动是最烦人的那类交互。
var searchOrder = []api.MediaType{
	api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum,
	api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip,
	api.MediaTypeVoice, api.MediaTypeSong,
}

// SearchAll GET /api/v2/search — 跨全部类型, 返回分组结果。
//
// ⭐ 固定扇出: 每个类型都走它自己的 SearchByKeyword, 一条固定路径。
// types 是【过滤器】(少调几个下游), ⛔ 不是开关 ——
// 无论传什么, 每个类型走的都是同一条 RPC, 不存在"因为传了 X 所以改调 Y"。
//
// ⚠️ 权限过滤: 无 content:adult 时成人类型【整组不出现】,
// ⛔ 不返回一个"已锁定"的空组 —— 那等于告诉未登录者这些内容存在。
//
// ⚠️ 单组失败不拖累整体: 该组省略。搜索少一类好过整个搜索框报错。
func (h *Handler) SearchAll(ctx context.Context, req api.SearchAllRequestObject) (api.SearchAllResponseObject, error) {
	q := strings.TrimSpace(req.Params.Q)
	if q == "" {
		return api.SearchAll200JSONResponse{Groups: []api.SearchGroup{}}, nil
	}
	limit := int32(searchDefaultLimit)
	if req.Params.Limit != nil && *req.Params.Limit > 0 {
		limit = int32(*req.Params.Limit)
	}
	canAdult := shared.HasPermission(ctx, shared.PermContentAdult)
	want := parseTypes(req.Params.Types)

	fetchers := map[api.MediaType]func(context.Context) ([]api.MediaCard, error){
		api.MediaTypeAnime: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Anime.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &animev1.SearchByKeywordRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) })
		},
		api.MediaTypeDrama: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Drama.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &dramav1.SearchByKeywordRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) })
		},
		api.MediaTypeMovie: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Movie.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &moviev1.SearchByKeywordRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) })
		},
		api.MediaTypeAlbum: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Music.SearchAlbums(ctx, client.NewMediaRequest(ctx, &musicv1.SearchAlbumsRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()) })
		},
		api.MediaTypeSong: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Music.SearchSongs(ctx, client.NewMediaRequest(ctx, &musicv1.SearchSongsRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromMusicSong(r.Msg.GetPage().GetItems()) })
		},
		api.MediaTypeAv: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Av.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &avv1.SearchByKeywordRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) })
		},
		api.MediaTypeUraanime: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.UraAnime.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &uraanimev1.SearchByKeywordRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) })
		},
		api.MediaTypeThreed: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Threed.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &threedv1.SearchByKeywordRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromThreed(r.Msg.GetPage().GetItems()) })
		},
		api.MediaTypeClip: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Clip.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &clipv1.SearchByKeywordRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromClip(r.Msg.GetPage().GetItems()) })
		},
		// ⭐ voice 下游额外搜简介 (title / author / description), 见契约 search 的描述。
		api.MediaTypeVoice: func(ctx context.Context) ([]api.MediaCard, error) {
			r, err := h.media.Voice.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &voicev1.SearchByKeywordRequest{Keyword: q, Page: 1, PageSize: limit}))
			return cardsOrErr(err, func() []api.MediaCard { return shared.CardsFromVoice(r.Msg.GetPage().GetItems()) })
		},
	}

	results := make([][]api.MediaCard, len(searchOrder))
	var wg sync.WaitGroup
	for i, mt := range searchOrder {
		if shared.IsAdultType(mt) && !canAdult {
			continue // ⭐ 整组不出现
		}
		if want != nil && !want[mt] {
			continue // 过滤器: 客户端只要这几类
		}
		f := fetchers[mt]
		if f == nil {
			continue
		}
		wg.Add(1)
		go func(i int, f func(context.Context) ([]api.MediaCard, error)) {
			defer wg.Done()
			cards, err := f(ctx)
			if err != nil {
				return // 单组失败 = 该组省略
			}
			results[i] = cards
		}(i, f)
	}
	wg.Wait()

	groups := make([]api.SearchGroup, 0, len(searchOrder))
	for i, mt := range searchOrder {
		if len(results[i]) == 0 {
			continue // 契约: 无结果的类型整组不出现
		}
		groups = append(groups, api.SearchGroup{MediaType: mt, Items: results[i]})
	}
	return api.SearchAll200JSONResponse{Groups: groups}, nil
}

// parseTypes 解析 types 过滤器。返回 nil 表示"不过滤"(缺省 = 全部有权看的类型)。
//
// ⚠️ 不认识的值【忽略】而不是报错 —— 客户端与服务端版本不同步时,
// 多传一个新类型不该让整个搜索 400。
func parseTypes(raw *string) map[api.MediaType]bool {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	set := map[api.MediaType]bool{}
	for _, s := range strings.Split(*raw, ",") {
		if s = strings.TrimSpace(s); s != "" {
			set[api.MediaType(s)] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}
