package me

import (
	"context"
	"hash/fnv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// jst 是"今天"的判定时区。
//
// ⚠️ 必须显式钉住: 容器里 TZ 是 UTC, 用 time.Now() 的本地日期会让
// 日本时间每天早上 9 点之前还在发"昨天那一部"。
var jst = time.FixedZone("JST", 9*60*60)

// todayCandidate 是候选池里的一类。
type todayCandidate struct {
	typ api.MediaType
	// count 返回该类型的总数; pick 取第 idx 条 (0 起)。
	count func(context.Context) (int64, error)
	pick  func(context.Context, int64) (api.MediaCard, bool, error)
}

// GetTodayPick GET /api/v2/me/today —— 首页那张唯一的卡。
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
func (h *Handler) GetTodayPick(ctx context.Context, _ api.GetTodayPickRequestObject) (api.GetTodayPickResponseObject, error) {
	now := time.Now().In(jst)
	date := now.Format("2006-01-02")

	// ⭐ 候选池【永远】不含私密内容 —— "今天一部"也在案头上, 与"正在看"同一条规则
	// (用户 2026-09-08 裁定)。⚠️ 与权限无关: 有 content:adult 的人也不该在首页
	// 被推一部 av。⛔ 不要把 HasPermission 加回来。
	pool := h.candidates()
	if len(pool) == 0 {
		return api.GetTodayPick204Response{}, nil
	}

	// ⚠️ 种子里【必须】有用户 id, 否则全站所有人同一天看到同一部 ——
	// 取不到用户 id (理论上不会发生, v2 全树需登录) 时退化成按日期,
	// ⛔ 而不是报错: 首页那张卡不该因为一个 header 缺失就整个不出。
	seed := hashOf(userIDOf(ctx) + "|" + date)

	// ⭐ 从种子决定的位置开始【顺序试】每一类, 而不是只试一类:
	// 某一类可能一部作品都没有 (新站、或权限收窄后), 只试一次会返回 204,
	// 而库里其实有内容。
	n := uint64(len(pool))
	for i := uint64(0); i < n; i++ {
		c := pool[(seed+i)%n]
		total, err := c.count(ctx)
		if err != nil || total <= 0 {
			continue // 单类失败/为空 → 换下一类, ⛔ 不让整个首页 500
		}
		idx := int64(seed % uint64(total))
		card, ok, err := c.pick(ctx, idx)
		if err != nil || !ok {
			continue
		}
		reason := reasonFor(c.typ)
		return api.GetTodayPick200JSONResponse{
			Card:   card,
			Date:   openapi_types.Date{Time: now},
			Reason: &reason,
		}, nil
	}
	return api.GetTodayPick204Response{}, nil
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
