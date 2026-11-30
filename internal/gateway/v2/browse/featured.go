package browse

import (
	"context"
	"sync"
	"time"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// featuredPerType 主打位里每一类新入库取几部。
//
// ⚠️ 加上今日一影共 1 + 3×featuredPerType 张 —— 这也是取简介的 GetByID 扇出量。
const featuredPerType = 2

// featuredTypes 新入库的取数顺序, 也是交错顺序 (动画, 电影, 剧集, 动画, …)。
// ⭐ 只有公开的影视三类 —— 主打位在首页, 私密内容不进首页 (与今日一影同一条规则)。
var featuredTypes = []api.MediaType{api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeDrama}

// GetFeatured GET /api/v2/browse/featured —— 首页主打位 (可选登录)。
//
// ⭐ 阵容在后端定, 客户端只按顺序摆: 第一张是今日一影 (与 /browse/today 同一部),
// 其后是各类最新入库, 交错排列, 同一部只出现一次。
// ⭐ 卡片带简介: 列表查询在库里就剔掉了简介列 (见 media 的 OmitDetailOnly),
// 所以这里对选中的几张各取一次详情 —— 只有 7 张, ⛔ 不要把这条路径挪到片库或列表接口上。
func (h *Handler) GetFeatured(ctx context.Context, _ api.GetFeaturedRequestObject) (api.GetFeaturedResponseObject, error) {
	return api.GetFeatured200JSONResponse(api.FeaturedList{Items: h.featured(ctx, time.Now())}), nil
}

func (h *Handler) featured(ctx context.Context, at time.Time) []api.FeaturedItem {
	items := make([]api.FeaturedItem, 0, 1+len(featuredTypes)*featuredPerType)
	seen := map[string]bool{}
	add := func(kind api.FeaturedItemKind, c api.MediaCard) {
		key := string(c.MediaType) + ":" + itoa64(c.MediaId)
		if seen[key] {
			return
		}
		seen[key] = true
		items = append(items, api.FeaturedItem{Kind: kind, Card: c})
	}

	if card, _, ok := h.todayVideo(ctx, at); ok {
		add(api.FeaturedItemKindToday, card)
	}
	recent := h.featuredRecent(ctx)
	for i := 0; i < featuredPerType; i++ {
		for _, cards := range recent {
			if i < len(cards) {
				add(api.FeaturedItemKindRecent, cards[i])
			}
		}
	}
	h.fillSynopses(ctx, items)
	return items
}

// featuredRecent 并发取各类最新入库; 某一类失败 = 该类缺席 (记降级日志)。
func (h *Handler) featuredRecent(ctx context.Context) [][]api.MediaCard {
	out := make([][]api.MediaCard, len(featuredTypes))
	var wg sync.WaitGroup
	for i, mt := range featuredTypes {
		wg.Add(1)
		go func(i int, mt api.MediaType) {
			defer wg.Done()
			cards, err := h.newestOf(ctx, mt)
			if err != nil {
				shared.LogDegraded(ctx, "browse.featured.recent", err, "media_type", string(mt))
				return
			}
			out[i] = cards
		}(i, mt)
	}
	wg.Wait()
	return out
}

func (h *Handler) newestOf(ctx context.Context, mt api.MediaType) ([]api.MediaCard, error) {
	m := h.media
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
			OrderBy: animev1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: featuredPerType}))
		if err != nil {
			return nil, err
		}
		return shared.CardsFromAnime(r.Msg.GetPage().GetItems()), nil
	case api.MediaTypeMovie:
		r, err := m.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
			OrderBy: moviev1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: featuredPerType}))
		if err != nil {
			return nil, err
		}
		return shared.CardsFromMovie(r.Msg.GetPage().GetItems()), nil
	case api.MediaTypeDrama:
		r, err := m.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
			OrderBy: dramav1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: featuredPerType}))
		if err != nil {
			return nil, err
		}
		return shared.CardsFromDrama(r.Msg.GetPage().GetItems()), nil
	}
	return nil, nil
}

// fillSynopses 并发给每张卡补上简介。取不到的那张照出, 只是没有 description。
func (h *Handler) fillSynopses(ctx context.Context, items []api.FeaturedItem) {
	var wg sync.WaitGroup
	for i := range items {
		wg.Add(1)
		go func(c *api.MediaCard) {
			defer wg.Done()
			desc, err := h.synopsisOf(ctx, c.MediaType, c.MediaId)
			if err != nil {
				shared.LogDegraded(ctx, "browse.featured.synopsis", err, "media_type", string(c.MediaType), "media_id", c.MediaId)
				return
			}
			c.Description = shared.OptStr(desc)
		}(&items[i].Card)
	}
	wg.Wait()
}

func (h *Handler) synopsisOf(ctx context.Context, mt api.MediaType, id int64) (string, error) {
	m := h.media
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.GetByID(ctx, client.NewMediaRequest(ctx, &animev1.GetByIDRequest{Id: id}))
		if err != nil {
			return "", err
		}
		return r.Msg.GetDetail().GetAnime().GetDescription(), nil
	case api.MediaTypeMovie:
		r, err := m.Movie.GetByID(ctx, client.NewMediaRequest(ctx, &moviev1.GetByIDRequest{Id: id}))
		if err != nil {
			return "", err
		}
		return r.Msg.GetDetail().GetMovie().GetDescription(), nil
	case api.MediaTypeDrama:
		r, err := m.Drama.GetByID(ctx, client.NewMediaRequest(ctx, &dramav1.GetByIDRequest{Id: id}))
		if err != nil {
			return "", err
		}
		return r.Msg.GetDetail().GetDrama().GetDescription(), nil
	}
	return "", nil
}
