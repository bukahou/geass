package browse

import (
	"context"
	"fmt"
	"sort"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ListAnimeSeasons GET /api/v2/browse/anime/seasons — 在用季度清单 (新到旧)。
//
// 下游 ListUsedSeasons 返回 "2026夏" 这样的中文串与每季作品数 (一条 GROUP BY),
// 这里翻译成契约的 (year, season, count)。⚠️ 翻译只在 shared 里发生。
func (h *Handler) ListAnimeSeasons(ctx context.Context, _ api.ListAnimeSeasonsRequestObject) (api.ListAnimeSeasonsResponseObject, error) {
	resp, err := h.media.Anime.ListUsedSeasons(ctx, client.NewMediaRequest(ctx, &animev1.ListUsedSeasonsRequest{}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetItems()
	items := make([]api.SeasonRef, 0, len(raw))
	for _, sc := range raw {
		y, s, ok := shared.ParseSeasonKey(sc.GetSeason())
		if !ok {
			// DB 里混进别的写法时跳过该条, ⛔ 不报错 ——
			// 一条脏数据不该让整个季度目录打不开。
			continue
		}
		items = append(items, api.SeasonRef{Year: y, Season: api.Season(s), Count: int(sc.GetCount())})
	}
	// 新到旧。⚠️ 下游的顺序不做保证, 这里显式排。
	sort.Slice(items, func(i, j int) bool {
		return shared.SeasonSortKey(items[i].Year, string(items[i].Season)) >
			shared.SeasonSortKey(items[j].Year, string(items[j].Season))
	})
	return api.ListAnimeSeasons200JSONResponse{Items: items}, nil
}

// ListAnimeBySeason GET /api/v2/browse/anime/seasons/{year}/{season} — 单季度作品。
func (h *Handler) ListAnimeBySeason(ctx context.Context, req api.ListAnimeBySeasonRequestObject) (api.ListAnimeBySeasonResponseObject, error) {
	key := shared.SeasonKey(req.Year, string(req.Season))
	if key == "" {
		// ⛔ 不拼出一个查不到的键 —— 那会让调用方以为"查询成功但没有数据"。
		return nil, connect.NewError(connect.CodeInvalidArgument, shared.ErrBadSeason(string(req.Season)))
	}
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	r, err := h.media.Anime.ListBySeason(ctx, client.NewMediaRequest(ctx,
		&animev1.ListBySeasonRequest{Season: key, Page: page, PageSize: size}))
	if err != nil {
		return nil, err
	}
	cards := shared.CardsFromAnime(r.Msg.GetPage().GetItems())
	return api.ListAnimeBySeason200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(req.Params.Limit, req.Params.Cursor, len(cards))),
	}), nil
}

// ListAnimeAcrossSeasons GET /api/v2/browse/anime/by-season — 跨季度连续游标 (新到旧)。
//
// ⭐ 为什么需要它: 设计是"往下滚就是往回翻时间"。若客户端按单季度端点逐季拉,
// 滚到 2023 要串行 12 次请求, 每次都要等 —— 而站内只有 105 部动漫、46 个季度,
// 一条按发布日排序的游标列表就够了。
//
// ⚠️ 排序用下游的 release_date desc, 而不是 season 串的字典序 ——
// "2026夏" > "2026春" 在字典序里恰好成立, 但 "2026冬" 会排在最前 (冬<春<夏<秋
// 只是拼音巧合)。⛔ 不要依赖那个巧合。
func (h *Handler) ListAnimeAcrossSeasons(ctx context.Context, req api.ListAnimeAcrossSeasonsRequestObject) (api.ListAnimeAcrossSeasonsResponseObject, error) {
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	r, err := h.media.Anime.Query(ctx, client.NewMediaRequest(ctx, &animev1.QueryRequest{
		OrderBy: animev1.OrderField_ORDER_FIELD_RELEASE_DATE, Page: page, PageSize: size,
	}))
	if err != nil {
		return nil, err
	}
	raw := r.Msg.GetPage().GetItems()
	items := make([]api.AnimeSeasonCard, 0, len(raw))
	for _, a := range raw {
		if a == nil {
			continue
		}
		y, s, ok := shared.ParseSeasonKey(a.GetSeason())
		if !ok {
			// 季度串解不出来时仍然给卡, 只是不带 year/season ——
			// ⛔ 不跳过: 那会让"看得见的作品数"少于实际, 而且没有症状。
			y, s = 0, string(api.SeasonWinter)
		}
		items = append(items, api.AnimeSeasonCard{
			Card: shared.CardFromAnime(a), Year: y, Season: api.Season(s),
		})
	}
	next := shared.NextCursor(req.Params.Limit, req.Params.Cursor, len(items))
	return api.ListAnimeAcrossSeasons200JSONResponse{
		Items: items, NextCursor: shared.OptStr(next),
	}, nil
}

// QueryAnimeV2 POST /api/v2/browse/anime/query — 可组合筛选。
//
// ⭐ 唯一的 POST 查询体端点 (参数是一个对象: 数组 + 枚举组合)。
// ⚠️ body 【1:1】映射到 media.Anime.Query 一条 RPC, 每个字段都是那条 RPC 的过滤器。
// ⛔ 这里没有、也不得有"填了哪个字段就调哪个 RPC"的分支 —— 那正是 v1
// /api/anime/query 的病 (它的注释写着"按 query 分发到 6 个下游 RPC 之一")。
func (h *Handler) QueryAnimeV2(ctx context.Context, req api.QueryAnimeV2RequestObject) (api.QueryAnimeV2ResponseObject, error) {
	in := req.Body
	if in == nil {
		in = &api.AnimeQueryV2Input{}
	}
	// ⛔ 不认识的 order、越界的 limit、不是 nextCursor 的 cursor、超过上限的数组一律 400,
	// 不回落到默认值 —— 回落会让客户端分不出「这个值没生效」与「生效了」。
	if in.Order != nil && !in.Order.Valid() {
		return nil, shared.BadRequest(fmt.Sprintf("order 不认识: %q (可选 rating_desc / release_desc / added_desc)", *in.Order))
	}
	for _, arr := range []struct {
		name string
		n    int
	}{{"tagIds", len(deref(in.TagIds))}, {"years", len(deref(in.Years))}, {"studios", len(deref(in.Studios))}} {
		if arr.n > maxAnimeQueryItems {
			return nil, shared.BadRequest(fmt.Sprintf("%s 最多 %d 个, 收到 %d 个", arr.name, maxAnimeQueryItems, arr.n))
		}
	}
	page, size, err := shared.StrictPageParams(in.Limit, in.Cursor)
	if err != nil {
		return nil, err
	}
	// isCompleted 也是下游 Query 的条件 (在 WHERE 里筛): 每页是筛完的、total 是筛完的总数。
	q := &animev1.QueryRequest{Page: page, PageSize: size, OrderBy: orderField(in.Order), IsCompleted: in.IsCompleted}
	if in.TagIds != nil {
		q.TagIds = *in.TagIds
	}
	// ⚠️ 下游 Query 的 studio / year 都是【单值】, 而契约收的是数组 ——
	// 取第一个。⛔ 不在网关里循环调多次再合并: 那会让一个 URL 背后
	// 出现"调几次下游取决于输入", 正是硬规则禁止的形状。
	// ⇒ 真要多值 OR, 应在 media.Query 里支持 repeated, 而不是在这里绕。
	if in.Studios != nil && len(*in.Studios) > 0 {
		q.Studio = (*in.Studios)[0]
	}
	if in.Years != nil && len(*in.Years) > 0 {
		q.Year = itoa64(int64((*in.Years)[0]))
	}
	r, err := h.media.Anime.Query(ctx, client.NewMediaRequest(ctx, q))
	if err != nil {
		return nil, err
	}
	p := r.Msg.GetPage()
	total := int(p.GetTotal())
	return api.QueryAnimeV2200JSONResponse(api.MediaCardPage{
		Items:      shared.CardsFromAnime(p.GetItems()),
		NextCursor: shared.OptStr(shared.NextCursor(in.Limit, in.Cursor, len(p.GetItems()))),
		Total:      &total,
	}), nil
}

// maxAnimeQueryItems 动漫组合筛选各数组的上限 (与契约的 maxItems 相同)。
const maxAnimeQueryItems = 20

// orderField 把契约的排序枚举翻译成下游的 OrderField。
//
// ⚠️ 这是【值映射】不是分发: 无论哪个值, 调的都是同一条 Query RPC。
func orderField(o *api.AnimeQueryV2InputOrder) animev1.OrderField {
	if o == nil {
		return animev1.OrderField_ORDER_FIELD_RELEASE_DATE
	}
	switch *o {
	case api.AnimeQueryV2InputOrderRatingDesc:
		return animev1.OrderField_ORDER_FIELD_RATING
	case api.AnimeQueryV2InputOrderAddedDesc:
		return animev1.OrderField_ORDER_FIELD_CREATED_AT
	default:
		return animev1.OrderField_ORDER_FIELD_RELEASE_DATE
	}
}

var _ = context.Background
