package browse

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// searchDefaultLimit / searchMaxLimit 每组默认给几条、最多给几条 (契约: 默认 5, 最大 20)。
const (
	searchDefaultLimit = 5
	searchMaxLimit     = 20
)

// searchOrder 是分组的固定展示顺序。
//
// ⚠️ 固定顺序而不是"按结果多少排" —— 用户对 tab 位置有肌肉记忆,
// 让它随每次搜索结果跳动是最烦人的那类交互。
var searchOrder = []api.MediaType{
	api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum,
	api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip,
	api.MediaTypeVoice, api.MediaTypeSong,
}

// searchHit 一个类型的一页命中: 本页卡片 + 该类型命中总数。
type searchHit struct {
	cards []api.MediaCard
	total int64
}

// pageHit 把"下游错误 + 取卡片 + 取总数"收成一个 searchHit, 让下面的路由表每行一句。
func pageHit(err error, cards func() []api.MediaCard, total func() int64) (searchHit, error) {
	if err != nil {
		return searchHit{}, err
	}
	return searchHit{cards: cards(), total: total()}, nil
}

// SearchAll GET /api/v2/search — 按领域 (公开 / 私密) 搜索, 结果按类型分组, 每组带总数与分页。
//
// ⭐ 2026-10-11 用户裁定: 公开检索与私密检索【分开】。domain 缺省 public;
// 哪个类型属于哪个领域只看 shared.IsAdultType —— 与 browse / detail 同一张判据表。
// ⭐ 固定扇出: 每个类型都走它自己的 SearchByKeyword, 一条固定路径。
// types 是领域内的【过滤器】(少调几个下游), ⛔ 不是开关。
// ⭐ 分页: cursor 只在恰好一个类型时有效 (看某一组的更多); 多类型时每组都从第一页取。
//
// ⚠️ 单组失败不拖累整体: 该组省略, 并在 missing 里说明是哪一类。搜索少一类好过整个搜索框报错。
// ⛔ 但一组都没有、而其中有组是取失败的, 就不能答成「没有结果」⇒ 返回那次失败 (见 shared.Failures)。
func (h *Handler) SearchAll(ctx context.Context, req api.SearchAllRequestObject) (api.SearchAllResponseObject, error) {
	q := strings.TrimSpace(req.Params.Q)
	private := req.Params.Domain != nil && *req.Params.Domain == api.ContentDomainPrivate
	// ⚠️ 门禁先于空查询判断: 无权者对私密域的任何请求都被拒 (访客 401 / 登录无权 403), ⛔ 不因 q 为空而放过
	if err := shared.RequirePrivate(ctx, private); err != nil {
		return nil, err
	}
	if q == "" {
		return api.SearchAll200JSONResponse{Groups: []api.SearchGroup{}, Total: new(int64)}, nil
	}
	limit := shared.ClampLimit(req.Params.Limit, searchDefaultLimit, searchMaxLimit)

	// 本次要搜的类型: 领域内 ∩ 过滤器, 按固定展示顺序
	want := parseTypes(req.Params.Types)
	types := make([]api.MediaType, 0, len(searchOrder))
	for _, mt := range searchOrder {
		if shared.IsAdultType(mt) == private && (want == nil || want[mt]) {
			types = append(types, mt)
		}
	}
	offset := 0
	if req.Params.Cursor != nil && *req.Params.Cursor != "" {
		if len(types) != 1 {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("翻页时 types 只能指定一个类型"))
		}
		offset = shared.DecodeOffsetCursor(*req.Params.Cursor)
	}
	// ⚠️ 下游是 page 制: 游标只由本端点生成 (总是 limit 的整数倍), 客户端翻页时 limit 保持不变即可整除
	page := int32(offset)/limit + 1

	fetchers := map[api.MediaType]func(context.Context) (searchHit, error){
		api.MediaTypeAnime: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Anime.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &animev1.SearchByKeywordRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromAnime(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		api.MediaTypeDrama: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Drama.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &dramav1.SearchByKeywordRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromDrama(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		api.MediaTypeMovie: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Movie.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &moviev1.SearchByKeywordRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromMovie(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		api.MediaTypeAlbum: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Music.SearchAlbums(ctx, client.NewMediaRequest(ctx, &musicv1.SearchAlbumsRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		api.MediaTypeSong: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Music.SearchSongs(ctx, client.NewMediaRequest(ctx, &musicv1.SearchSongsRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromMusicSong(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		api.MediaTypeAv: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Av.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &avv1.SearchByKeywordRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromAV(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		api.MediaTypeUraanime: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.UraAnime.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &uraanimev1.SearchByKeywordRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		api.MediaTypeThreed: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Threed.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &threedv1.SearchByKeywordRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromThreed(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		api.MediaTypeClip: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Clip.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &clipv1.SearchByKeywordRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromClip(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		// ⭐ voice 下游额外搜简介 (title / author / description), 见契约 search 的描述。
		api.MediaTypeVoice: func(ctx context.Context) (searchHit, error) {
			r, err := h.media.Voice.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &voicev1.SearchByKeywordRequest{Keyword: q, Page: page, PageSize: limit}))
			return pageHit(err, func() []api.MediaCard { return shared.CardsFromVoice(r.Msg.GetPage().GetItems()) }, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
	}

	results := make([]searchHit, len(types))
	var wg sync.WaitGroup
	var fails shared.Failures
	var actresses []api.ActressCount
	if offset == 0 && slices.Contains(types, api.MediaTypeAv) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			actresses = h.searchActresses(ctx, q, &fails)
		}()
	}
	for i, mt := range types {
		f := fetchers[mt]
		if f == nil {
			continue
		}
		wg.Add(1)
		go func(i int, f func(context.Context) (searchHit, error)) {
			defer wg.Done()
			hit, err := f(ctx)
			if err != nil {
				fails.AddType(ctx, "search.group", types[i], err)
				return // 单组失败 = 该组省略
			}
			results[i] = hit
		}(i, f)
	}
	wg.Wait()

	groups := make([]api.SearchGroup, 0, len(types))
	var total int64
	for i, mt := range types {
		hit := results[i]
		if len(hit.cards) == 0 {
			continue // 契约: 无结果的类型整组不出现 (翻页翻过头也是空组 ⇒ 省略)
		}
		g := api.SearchGroup{MediaType: mt, Items: hit.cards, Total: hit.total}
		if next := int64(offset) + int64(len(hit.cards)); next < hit.total {
			c := shared.EncodeOffsetCursor(int(next))
			g.NextCursor = &c
		}
		groups = append(groups, g)
		total += hit.total
	}
	if err := fails.ErrIfEmpty(len(groups) + len(actresses)); err != nil {
		return nil, err
	}
	out := api.SearchResult{Groups: groups, Missing: fails.Missing()}
	// ⛔ 有没搜成的类时不给合计: 那是一个偏小的数
	if out.Missing == nil {
		out.Total = &total
	}
	if len(actresses) > 0 {
		out.Actresses = &actresses
	}
	return api.SearchAll200JSONResponse(out), nil
}

// searchActressMax 搜索里「主演」命中最多给几位。
const searchActressMax = 20

// searchActresses 名字包含关键词的 AV 主演 + 部数 + 配图 (只在私密域的第一页)。
//
// ⭐ 匹配、计数、排序都在下游 (av.ListFacetStats 带 keyword, 拆合演的规则与主演目录同一份);
// 失败 = 这一组省略 (记降级日志), ⛔ 不让整个搜索失败 —— 与各类型分组的降级同一条规矩。
func (h *Handler) searchActresses(ctx context.Context, q string, fails *shared.Failures) []api.ActressCount {
	stats, err := h.listFacetStats(ctx, api.MediaTypeAv, facetv1.Dim_DIM_ACTRESS, q, searchActressMax, "", facetv1.FacetOrder_FACET_ORDER_COUNT)
	if err != nil {
		fails.AddKind(ctx, "search.actresses", api.MissingKindActresses, err)
		return nil
	}
	out := make([]api.ActressCount, 0, len(stats))
	for _, s := range stats {
		out = append(out, api.ActressCount{Name: s.GetValue(), Count: int(s.GetCount()), ImageUrl: shared.OptStr(s.GetImageUrl())})
	}
	return out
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
