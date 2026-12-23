package browse

import (
	"context"
	"sync"
	"time"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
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
//
//mediatype:except album song av ura_anime threed clip voice -- 首页主打位只有公开的影视三类
var featuredTypes = []api.MediaType{api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeDrama}

// GetFeatured GET /api/v2/browse/featured —— 首页主打位 (可选登录)。
//
// ⭐ 阵容在后端定, 客户端只按顺序摆: 第一张是今日一影 (与 /browse/today 同一部),
// 其后是各类最新入库, 交错排列, 同一部只出现一次。
// ⭐ 卡片带简介: 列表查询在库里就剔掉了简介列 (见 media 的 OmitDetailOnly),
// 所以这里对选中的几张各取一次详情 —— 只有 7 张, ⛔ 不要把这条路径挪到片库或列表接口上。
//
// domain=private: 私密首页的主打位 (需 content:adult), 见 featuredPrivate。
func (h *Handler) GetFeatured(ctx context.Context, req api.GetFeaturedRequestObject) (api.GetFeaturedResponseObject, error) {
	if req.Params.Domain != nil && *req.Params.Domain == api.ContentDomainPrivate {
		if err := shared.RequirePrivate(ctx, true); err != nil {
			return nil, err
		}
		items, err := h.featuredPrivate(ctx)
		if err != nil {
			return nil, err
		}
		return api.GetFeatured200JSONResponse(api.FeaturedList{Items: items}), nil
	}
	items, err := h.featured(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	return api.GetFeatured200JSONResponse(api.FeaturedList{Items: items}), nil
}

// featured 公开主打位的阵容。一张都凑不出、且有类是取失败的 → 返回那次失败, ⛔ 不答成空阵容。
// 只少了某一类时不说: 阵容是挑出来的几张, 不代表「就这么多」。
func (h *Handler) featured(ctx context.Context, at time.Time) ([]api.FeaturedItem, error) {
	var fails shared.Failures
	items := make([]api.FeaturedItem, 0, 1+len(featuredTypes)*featuredPerType)
	seen := map[string]bool{}
	add := func(kind api.FeaturedKind, c api.MediaCard) {
		key := string(c.MediaType) + ":" + itoa64(c.MediaId)
		if seen[key] {
			return
		}
		seen[key] = true
		items = append(items, api.FeaturedItem{Kind: kind, Card: c})
	}

	if card, _, ok := h.todayVideo(ctx, at, &fails); ok {
		add(api.FeaturedKindToday, card)
	}
	recent := h.featuredRecent(ctx, &fails)
	for i := 0; i < featuredPerType; i++ {
		for _, cards := range recent {
			if i < len(cards) {
				add(api.FeaturedKindRecent, cards[i])
			}
		}
	}
	if err := fails.ErrIfEmpty(len(items)); err != nil {
		return nil, err
	}
	h.fillSynopses(ctx, items)
	return items, nil
}

// featuredRecent 并发取各类最新入库; 某一类失败 = 该类缺席 (记降级日志)。
func (h *Handler) featuredRecent(ctx context.Context, fails *shared.Failures) [][]api.MediaCard {
	out := make([][]api.MediaCard, len(featuredTypes))
	var wg sync.WaitGroup
	for i, mt := range featuredTypes {
		wg.Add(1)
		go func(i int, mt api.MediaType) {
			defer wg.Done()
			cards, err := h.newestOf(ctx, mt)
			if err != nil {
				fails.AddSilent(ctx, "browse.featured.recent", err, "media_type", string(mt))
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
	//mediatype:except album song av ura_anime threed clip voice -- 只取 featuredTypes 里的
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
	//mediatype:except album song av ura_anime threed clip voice -- 只取 featuredTypes 里的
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

// ===== 私密首页的主打位 =====

// privateFeaturedSlot 私密主打位里一类取几部、按什么排、标什么 kind。
type privateFeaturedSlot struct {
	mt    api.MediaType
	n     int
	order listOrder
	kind  api.FeaturedKind
}

// privateFeaturedLineup 私密主打位的阵容, 也是交错顺序 (AV, 里番, 3D, 短剧, AV, 里番)。
//
// ⭐ AV / 里番 / 3D 取最新发布 (私密内容没有评分, 主打位要新); 短剧取最新入库 (发行日不可靠)。
// 音声没有图, 不进主打位。⛔ 不按天轮换: 主打位不自动换 (私密内容不该自己动), 同一批数据同一个阵容。
//
//mediatype:except anime drama movie album song voice -- 只有私密类型; 音声没有图
var privateFeaturedLineup = []privateFeaturedSlot{
	{api.MediaTypeAv, 2, orderReleased, api.FeaturedKindReleased},
	{api.MediaTypeUraanime, 2, orderReleased, api.FeaturedKindReleased},
	{api.MediaTypeThreed, 1, orderReleased, api.FeaturedKindReleased},
	{api.MediaTypeClip, 1, orderAdded, api.FeaturedKindRecent},
}

// privateFeaturedPool 每一类从最新的前几部里挑 (有剧照的优先)。
const privateFeaturedPool = 8

// featuredStillMax 每项带几张剧照 (主打位的拼图用)。
const featuredStillMax = 3

// featuredPrivate 私密主打位: 各类并发取候选, 有剧照的优先, 交错排列; 再给每张补简介与剧照。
// 某一类取不到 = 该类缺席 (记降级日志), ⛔ 不让整段失败; 一张都凑不出时同 featured。
func (h *Handler) featuredPrivate(ctx context.Context) ([]api.FeaturedItem, error) {
	var fails shared.Failures
	picks := make([][]api.MediaCard, len(privateFeaturedLineup))
	var wg sync.WaitGroup
	for i, slot := range privateFeaturedLineup {
		wg.Add(1)
		go func(i int, slot privateFeaturedSlot) {
			defer wg.Done()
			cards, err := h.fetchList(ctx, slot.mt, slot.order, noAlbumGroup, 1, privateFeaturedPool)
			if err != nil {
				fails.AddSilent(ctx, "browse.featured.private", err, "media_type", string(slot.mt))
				return
			}
			picks[i] = preferBackdrop(cards, slot.n)
		}(i, slot)
	}
	wg.Wait()

	items := make([]api.FeaturedItem, 0, 6)
	for round := 0; ; round++ {
		added := false
		for i, slot := range privateFeaturedLineup {
			if round < len(picks[i]) {
				items = append(items, api.FeaturedItem{Kind: slot.kind, Card: picks[i][round]})
				added = true
			}
		}
		if !added {
			break
		}
	}
	if err := fails.ErrIfEmpty(len(items)); err != nil {
		return nil, err
	}
	h.fillPrivateDetails(ctx, items)
	return items, nil
}

// preferBackdrop 取前 n 张: 有横版图 (剧照) 的在前, 各自保持原顺序 (下游给的是全序, 结果稳定)。
func preferBackdrop(cards []api.MediaCard, n int) []api.MediaCard {
	out := make([]api.MediaCard, 0, n)
	for _, pass := range []bool{true, false} {
		for _, c := range cards {
			if len(out) == n {
				return out
			}
			if hasBackdrop(c) == pass {
				out = append(out, c)
			}
		}
	}
	return out
}

func hasBackdrop(c api.MediaCard) bool { return c.BackdropUrl != nil && *c.BackdropUrl != "" }

// fillPrivateDetails 并发给每项补简介与前几张剧照 (一项一次 GetByID, 只有 6 项)。
// 取不到的那项照出, 只是没有简介 / 剧照。
func (h *Handler) fillPrivateDetails(ctx context.Context, items []api.FeaturedItem) {
	var wg sync.WaitGroup
	for i := range items {
		wg.Add(1)
		go func(it *api.FeaturedItem) {
			defer wg.Done()
			desc, stills, err := h.privateDetailOf(ctx, it.Card.MediaType, it.Card.MediaId)
			if err != nil {
				shared.LogDegraded(ctx, "browse.featured.private.detail", err, "media_type", string(it.Card.MediaType), "media_id", it.Card.MediaId)
				return
			}
			it.Card.Description = shared.OptStr(desc)
			if len(stills) > featuredStillMax {
				stills = stills[:featuredStillMax]
			}
			if len(stills) > 0 {
				it.StillUrls = &stills
			}
		}(&items[i])
	}
	wg.Wait()
}

// privateDetailOf 一部私密作品的简介与剧照 (av 没有简介; 短剧没有剧照)。
func (h *Handler) privateDetailOf(ctx context.Context, mt api.MediaType, id int64) (string, []string, error) {
	m := h.media
	//mediatype:except anime drama movie album song voice -- 只给私密主打位与代表作取简介和剧照; 音声没有图
	switch mt {
	case api.MediaTypeAv:
		r, err := m.Av.GetByID(ctx, client.NewMediaRequest(ctx, &avv1.GetByIDRequest{Id: id}))
		if err != nil {
			return "", nil, err
		}
		return "", r.Msg.GetDetail().GetStillUrls(), nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.GetByID(ctx, client.NewMediaRequest(ctx, &uraanimev1.GetByIDRequest{Id: id}))
		if err != nil {
			return "", nil, err
		}
		d := r.Msg.GetDetail()
		return d.GetUraAnime().GetDescription(), d.GetStillUrls(), nil
	case api.MediaTypeThreed:
		r, err := m.Threed.GetByID(ctx, client.NewMediaRequest(ctx, &threedv1.GetByIDRequest{Id: id}))
		if err != nil {
			return "", nil, err
		}
		d := r.Msg.GetDetail()
		return d.GetThreed().GetDescription(), d.GetStillUrls(), nil
	case api.MediaTypeClip:
		r, err := m.Clip.GetByID(ctx, client.NewMediaRequest(ctx, &clipv1.GetByIDRequest{Id: id}))
		if err != nil {
			return "", nil, err
		}
		return r.Msg.GetDetail().GetClip().GetDescription(), nil, nil
	}
	return "", nil, nil
}
