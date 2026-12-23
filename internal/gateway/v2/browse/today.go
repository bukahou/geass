package browse

import (
	"context"
	"hash/fnv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// todayCandidate 是候选池里的一类。
type todayCandidate struct {
	typ api.MediaType
	// count 返回该类型的总数; pick 取第 idx 条 (0 起)。
	count func(context.Context) (int64, error)
	pick  func(context.Context, int64) (api.MediaCard, bool, error)
}

// GetToday GET /api/v2/browse/today —— 案头 / 音乐页那一影一专 (可选登录)。
//
// ⭐ 2026-10-11 由 /me/today 搬来 (用户裁定 a): 它不是个人数据 —— 候选池固定、
// 只含公开内容, 用户 id 只用来打散种子 —— 放在 /me 下访客就拿不到,
// 而 ⛔ 不在 /me 下开例外 (网关按前缀判断登录, 「/me 下全是个人数据」这条规则要守住)。
func (h *Handler) GetToday(ctx context.Context, _ api.GetTodayRequestObject) (api.GetTodayResponseObject, error) {
	var fails shared.Failures
	out, ok := h.todayPick(ctx, time.Now(), &fails)
	if !ok {
		// 204 = 库里真的没有可推的; 是取失败的就返回那次失败
		if err := fails.ErrIfEmpty(0); err != nil {
			return nil, err
		}
		return api.GetToday204Response{}, nil
	}
	return api.GetToday200JSONResponse(out), nil
}

// todayPick 挑出今天的一影一专; 两格都空时 ok=false。
//
// # ⭐ 确定性挑选, 不是推荐
//
// 种子 = 用户 id + 当天 JST 日期。同一天刷新多少次都是同一部, 换一天才换。
// ⛔ 用随机数会让首页"今天一部"每次下拉都变, 那与这个位置的语义冲突。
//
// ⚠️ 它【不看】你的历史、不算相似度 —— 真正的推荐需要算法与离线计算,
// ⛔ 不要因为"这里已经有个挑选逻辑了"就往上加权重、加过滤, 那会变成一个
// 没人能解释结果的黑盒, 而它本来的价值就是可解释 (今天就是这一部)。
//
// ⚠️ 候选池【不含】私密内容, 且与权限无关 —— 见 candidates 的说明。
func (h *Handler) todayPick(ctx context.Context, at time.Time, fails *shared.Failures) (api.TodayPick, bool) {
	now := at.In(shared.SiteZone)

	seed := todaySeed(userIDOf(ctx), now)

	// ⭐ 设计稿是【两格】: 左一部影视, 右一张专辑。
	// ⚠️ 两格各自可缺 —— 库里没有专辑时右格省略, ⛔ 不能因此让整段消失。
	out := api.TodayPick{Date: openapi_types.Date{Time: now}}
	if card, typ, ok := h.todayVideo(ctx, now, fails); ok {
		out.Video = &card
		r := reasonFor(typ)
		out.Reason = &r
	}
	// ⚠️ 专辑用【不同的种子】(加一个常量偏移) —— 同一个种子会让两格在
	// 候选池大小相近时长期同步变化, ⛔ 看起来像"两格是联动的"。
	if card, _, ok := pickFrom(ctx, h.albumCandidates(), seed+0x9e3779b9, fails); ok {
		out.Album = &card
	}
	return out, out.Video != nil || out.Album != nil
}

// todayVideo 今天的那一部影视 —— /browse/today 的左格与 /browse/featured 的第一张共用这一个函数,
// ⛔ 不要在两处各挑一次: 两处结果一旦不同, 首页与"今天"就会说着不同的"今天一部"。
//
// ⭐ 候选池【永远】不含私密内容 —— "今天一部"也在案头上, 与"正在看"同一条规则
// (用户 2026-09-08 裁定)。⚠️ 与权限无关: 有 content:adult 的人也不该在首页
// 被推一部 av。⛔ 不要把 HasPermission 加回来。
func (h *Handler) todayVideo(ctx context.Context, at time.Time, fails *shared.Failures) (api.MediaCard, api.MediaType, bool) {
	return pickFrom(ctx, h.candidates(), todaySeed(userIDOf(ctx), at), fails)
}

// todaySeed 是挑选的种子。
//
// ⭐ 登录用户: 用户 id + 日期 ⇒ 每人每天各不相同。
// ⭐ 访客 (userID 为空): 只按日期 ⇒ 全站访客同一天同一部 —— 这是预期内的
// (2026-10-11 起 /browse/today 对访客开放); ⛔ 不要为此报错或返回空,
// 首页那张卡不该因为没登录就不出。
// ⚠️ 访客的种子串是 "|<日期>", 与任何登录用户的 "<id>|<日期>" 都不同 ——
// 用户 id 非空, 所以不存在"某个用户恰好和访客永远同一部"。
func todaySeed(userID string, now time.Time) uint64 {
	return hashOf(userID + "|" + now.In(shared.SiteZone).Format("2006-01-02"))
}

// pickFrom 从候选池里按种子挑一个。
//
// ⭐ 顺序试每一类而不是只试一类: 某一类可能一部作品都没有 (新站 / 权限收窄),
// 只试一次会让这一格空掉, 而库里其实有内容。
// 单类取失败 → 记进 fails、换下一类, ⛔ 不让整个首页 500。
func pickFrom(ctx context.Context, pool []todayCandidate, seed uint64, fails *shared.Failures) (api.MediaCard, api.MediaType, bool) {
	n := uint64(len(pool))
	if n == 0 {
		return api.MediaCard{}, "", false
	}
	for i := uint64(0); i < n; i++ {
		c := pool[(seed+i)%n]
		total, err := c.count(ctx)
		if err != nil {
			fails.AddSilent(ctx, "browse.today.count", err, "media_type", string(c.typ))
			continue
		}
		if total <= 0 {
			continue // 这一类没有作品 → 换下一类
		}
		idx := int64(seed % uint64(total))
		card, ok, err := c.pick(ctx, idx)
		if err != nil {
			fails.AddSilent(ctx, "browse.today.pick", err, "media_type", string(c.typ))
			continue
		}
		if !ok {
			continue
		}
		return card, c.typ, true
	}
	return api.MediaCard{}, "", false
}

// albumCandidates 是"今天"右格的候选池 —— 只有专辑。
//
// ⚠️ 与左格分开而不是合成一个池: 设计稿要的是【一部影视 + 一张专辑】,
// 合成一个池的话某些天会变成两张专辑或两部影视。
func (h *Handler) albumCandidates() []todayCandidate {
	return []todayCandidate{{
		typ: api.MediaTypeAlbum,
		// ⭐ 2026-09-16 起读【新表】music_album。
		// ⚠️⚠️ 这里必须跟着详情一起切: 两边 id 空间【不同】(旧表 74 张 / 新表 122 张),
		// 一边给旧 id、一边按新 id 查, 结果是"今天一张"点进去 404 或者张冠李戴 ——
		// 而那种错不会报任何异常, 只会让人以为是数据坏了。
		count: func(ctx context.Context) (int64, error) {
			r, err := h.media.Music.ListAlbumsByOrder(ctx, client.NewMediaRequest(ctx, &musicv1.ListAlbumsByOrderRequest{Page: 1, PageSize: 1}))
			return totalOrErr(err, func() int64 { return r.Msg.GetPage().GetTotal() })
		},
		pick: func(ctx context.Context, idx int64) (api.MediaCard, bool, error) {
			r, err := h.media.Music.ListAlbumsByOrder(ctx, client.NewMediaRequest(ctx, &musicv1.ListAlbumsByOrderRequest{Page: int32(idx) + 1, PageSize: 1}))
			if err != nil {
				return api.MediaCard{}, false, err
			}
			return firstCard(shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()))
		},
	}}
}

// candidates 组装候选池。
//
// ⭐ 【不含】任何私密类型 —— "今天一部"显示在案头首屏, 而用户 2026-09-08 裁定
// 私密内容不进案头。⚠️ 这与权限无关: 有 content:adult 的人也一样,
// 他要看就进私密空间。⛔ 不要加回一个 canAdult 参数。
//
// ⚠️ 顺序固定 —— 它参与取模, 变了会让所有人的"今天一部"跳一次。
// ⛔ 加新类型请追加在末尾, 不要插在中间。
func (h *Handler) candidates() []todayCandidate {
	//mediatype:except album song av ura_anime threed clip voice -- 私密内容不进首页; 专辑在 albumCandidates
	all := []todayCandidate{
		{typ: api.MediaTypeAnime, count: func(ctx context.Context) (int64, error) {
			r, err := h.media.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
				OrderBy: animev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: 1}))
			return totalOrErr(err, func() int64 { return r.Msg.GetPage().GetTotal() })
		}, pick: func(ctx context.Context, idx int64) (api.MediaCard, bool, error) {
			r, err := h.media.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
				OrderBy: animev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: int32(idx) + 1, PageSize: 1}))
			if err != nil {
				return api.MediaCard{}, false, err
			}
			return firstCard(shared.CardsFromAnime(r.Msg.GetPage().GetItems()))
		}},
		{typ: api.MediaTypeMovie, count: func(ctx context.Context) (int64, error) {
			r, err := h.media.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
				OrderBy: moviev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: 1}))
			return totalOrErr(err, func() int64 { return r.Msg.GetPage().GetTotal() })
		}, pick: func(ctx context.Context, idx int64) (api.MediaCard, bool, error) {
			r, err := h.media.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
				OrderBy: moviev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: int32(idx) + 1, PageSize: 1}))
			if err != nil {
				return api.MediaCard{}, false, err
			}
			return firstCard(shared.CardsFromMovie(r.Msg.GetPage().GetItems()))
		}},
		{typ: api.MediaTypeDrama, count: func(ctx context.Context) (int64, error) {
			r, err := h.media.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
				OrderBy: dramav1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: 1, PageSize: 1}))
			return totalOrErr(err, func() int64 { return r.Msg.GetPage().GetTotal() })
		}, pick: func(ctx context.Context, idx int64) (api.MediaCard, bool, error) {
			r, err := h.media.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
				OrderBy: dramav1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: int32(idx) + 1, PageSize: 1}))
			if err != nil {
				return api.MediaCard{}, false, err
			}
			return firstCard(shared.CardsFromDrama(r.Msg.GetPage().GetItems()))
		}},
	}

	// ⚠️ 兜底: 万一有人往上面的表里加了成人类型, 在这里挡掉 ——
	// ⛔ 不要只靠"表里别写"这条约定, 约定不会在 CI 里失败。
	out := all[:0:0]
	for _, c := range all {
		if !shared.IsAdultType(c.typ) {
			out = append(out, c)
		}
	}
	return out
}

// reasonFor 给用户看的一句话。⛔ 不是算法解释 —— 这里本来就没有算法。
func reasonFor(mt api.MediaType) string {
	//mediatype:except album song av ura_anime threed clip voice -- 用缺省那句
	switch mt {
	case api.MediaTypeAnime:
		return "今天的动漫"
	case api.MediaTypeMovie:
		return "今天的电影"
	case api.MediaTypeDrama:
		return "今天的剧集"
	default:
		return "今天的一部"
	}
}

func totalOrErr(err error, get func() int64) (int64, error) {
	if err != nil {
		return 0, err
	}
	return get(), nil
}

func firstCard(cards []api.MediaCard) (api.MediaCard, bool, error) {
	if len(cards) == 0 {
		return api.MediaCard{}, false, nil
	}
	return cards[0], true, nil
}

// hashOf 稳定散列。⚠️ 用 FNV 而不是 maphash —— 后者每进程一个随机种子,
// 于是"同一天同一个人"在不同 Pod 上会拿到不同的卡, 而网关是多副本的。
func hashOf(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

// userIDOf 取网关注入的用户 id (通过 forwardMetadata 存进 ctx 的那份)。
func userIDOf(ctx context.Context) string { return client.ForwardedUserID(ctx) }
