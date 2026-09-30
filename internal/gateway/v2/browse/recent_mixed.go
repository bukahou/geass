package browse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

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

// ListRecentMixed GET /api/v2/browse/recent?types=… —— 多类混排的"最新入库"。
//
// ⭐ Web 首页那张海报网格的数据源 (2026-09-30 改版)。默认档"全部" = 动漫 + 剧集 + 电影。
//
// # 为什么在网关归并而不是让前端合并
// 跨页归并是【有状态】的: 第 N 页从每一类的第几条开始, 取决于前 N-1 页各消费了多少。
// 放在前端 = 每个客户端各写一遍这套状态机; 放在这里 = 一处, 状态装进游标。
//
// # 全序
// (入库时间 DESC, 类型固定顺序, id DESC)。同一类内部与下游 ListByOrder 的
// (created_at DESC, id DESC) 一致, 所以归并不会打乱任何一类自己的顺序。
// ⚠️ 类型顺序必须固定 (mixedOrder), 与 types 参数的书写顺序无关 ——
// 否则 ?types=anime,movie 与 ?types=movie,anime 翻出来的是两种顺序。
//
// # ⚠️ 取数失败的策略与 related.go 【刻意相反】
// 推荐那边一组失败就丢掉那一组 (少一组推荐无伤大雅)。这里任何一类失败【整个请求失败】:
// 少了一类, 归并结果会悄悄缺掉那一类的作品, 而且游标里的各类偏移从此错位 ——
// 那比一次报错难查得多。
func (h *Handler) ListRecentMixed(ctx context.Context, req api.ListRecentMixedRequestObject) (api.ListRecentMixedResponseObject, error) {
	types, err := normalizeMixedTypes(req.Params.Types)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	// ⛔⛔ 门禁在取数之前, 且任何一类不过就整个 403 —— ⛔ 不是悄悄剔掉那一类,
	// 那会让客户端以为"这一类是空的"。
	for _, mt := range types {
		if err := shared.RequireAdult(ctx, mt); err != nil {
			return nil, err
		}
	}

	limit := shared.ResolveLimit(req.Params.Limit)
	offsets := decodeMixedCursor(req.Params.Cursor)

	candidates, err := h.fetchMixedWindows(ctx, types, offsets, limit)
	if err != nil {
		return nil, err
	}
	taken, consumed := mergeMixed(candidates, limit)

	cards := make([]api.MediaCard, 0, len(taken))
	for _, it := range taken {
		cards = append(cards, it.card)
	}
	next := ""
	// ⚠️ 与 shared.NextCursor 同一判据: 拿满了才给下一页 (拿不满 = 所有类都已见底)
	if len(taken) == limit {
		for mt, n := range consumed {
			offsets[mt] += n
		}
		next = encodeMixedCursor(offsets)
	}
	return api.ListRecentMixed200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(next),
	}), nil
}

// mixedOrder 同刻时的第二排序键 —— 类型的固定顺序, 也是 types 的白名单。
//
// ⛔ 不在这里的类型一律 400:
//   - album: "最新"按【发行日】(122 张的 created_at 只有 4 个取值), 与入库时间是两把尺子
//   - voice: 走 /browse/voice (系列聚合 + 组内集号正序)
//   - song:  走 /browse/song
var mixedOrder = []api.MediaType{
	api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie,
	api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip,
}

func mixedRank(mt api.MediaType) (int, bool) {
	for i, t := range mixedOrder {
		if t == mt {
			return i, true
		}
	}
	return 0, false
}

// normalizeMixedTypes 校验 + 去重 + 按固定顺序排好。
func normalizeMixedTypes(in []api.MediaType) ([]api.MediaType, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("types 不能为空")
	}
	seen := map[api.MediaType]bool{}
	out := make([]api.MediaType, 0, len(in))
	for _, mt := range in {
		if _, ok := mixedRank(mt); !ok {
			return nil, fmt.Errorf("%s 不能参与混排 (只接受按入库时间排序的视频类型)", mt)
		}
		if !seen[mt] {
			seen[mt] = true
			out = append(out, mt)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ri, _ := mixedRank(out[i])
		rj, _ := mixedRank(out[j])
		return ri < rj
	})
	return out, nil
}

// mixedItem 归并用的一条: 卡片 + 排序键。
type mixedItem struct {
	card      api.MediaCard
	mediaType api.MediaType
	createdAt time.Time
	id        int64
}

// mixedLess 全序: (入库时间 DESC, 类型固定顺序, id DESC)。
func mixedLess(a, b mixedItem) bool {
	if !a.createdAt.Equal(b.createdAt) {
		return a.createdAt.After(b.createdAt)
	}
	ra, _ := mixedRank(a.mediaType)
	rb, _ := mixedRank(b.mediaType)
	if ra != rb {
		return ra < rb
	}
	return a.id > b.id
}

// mergeMixed 从各类的候选里按全序取前 limit 条, 并报告每类各消费了几条。
//
// ⭐ 正确性前提: 每一类的候选【本身已按全序排好】, 且都是从该类的当前偏移开始的
// 连续 limit 条 —— 于是前 limit 条的全局最小集一定落在这些候选里 (任何一类最多贡献 limit 条)。
func mergeMixed(candidates map[api.MediaType][]mixedItem, limit int) ([]mixedItem, map[api.MediaType]int) {
	all := make([]mixedItem, 0)
	for _, items := range candidates {
		all = append(all, items...)
	}
	sort.SliceStable(all, func(i, j int) bool { return mixedLess(all[i], all[j]) })
	if len(all) > limit {
		all = all[:limit]
	}
	consumed := map[api.MediaType]int{}
	for _, it := range all {
		consumed[it.mediaType]++
	}
	return all, consumed
}

// mixedWindow 把"从第 offset 条起取 n 条"翻译成下游的 page 制。
//
// ⚠️ offset 一般【不是】n 的整数倍 (每页各类消费多少不定), 而下游只认 (page, pageSize)。
// ⇒ 以 n 为页大小取第 page 页, 不整除时再取下一页, 拼起来后跳过前 skip 条。
// (shared.PageParams 的注释早就预见了这一步: "取 ceil 后在应用层裁剪"。)
func mixedWindow(offset, n int) (page int32, skip int, needNext bool) {
	return int32(offset/n) + 1, offset % n, offset%n != 0
}

// fetchMixedWindows 并发取每一类的候选窗口。任何一类失败 ⇒ 整体失败 (见 ListRecentMixed)。
func (h *Handler) fetchMixedWindows(ctx context.Context, types []api.MediaType, offsets map[api.MediaType]int, n int) (map[api.MediaType][]mixedItem, error) {
	results := make([][]mixedItem, len(types))
	errs := make([]error, len(types))
	var wg sync.WaitGroup
	for i, mt := range types {
		wg.Add(1)
		go func(i int, mt api.MediaType) {
			defer wg.Done()
			results[i], errs[i] = h.fetchMixedWindow(ctx, mt, offsets[mt], n)
		}(i, mt)
	}
	wg.Wait()
	out := make(map[api.MediaType][]mixedItem, len(types))
	for i, mt := range types {
		if errs[i] != nil {
			return nil, errs[i]
		}
		out[mt] = results[i]
	}
	return out, nil
}

func (h *Handler) fetchMixedWindow(ctx context.Context, mt api.MediaType, offset, n int) ([]mixedItem, error) {
	page, skip, needNext := mixedWindow(offset, n)
	items, err := h.fetchMixedPage(ctx, mt, page, int32(n))
	if err != nil {
		return nil, err
	}
	// ⚠️ 第一页不满说明这一类已经见底, 不必再取下一页
	if needNext && len(items) == n {
		more, err := h.fetchMixedPage(ctx, mt, page+1, int32(n))
		if err != nil {
			return nil, err
		}
		items = append(items, more...)
	}
	if skip >= len(items) {
		return nil, nil
	}
	items = items[skip:]
	if len(items) > n {
		items = items[:n]
	}
	return items, nil
}

// fetchMixedPage 某一类按入库时间倒序的一页 —— 与 fetchRecent 同一条下游 RPC,
// 区别只在这里要带出排序键 (created_at / id), 卡片里没有它们。
func (h *Handler) fetchMixedPage(ctx context.Context, mt api.MediaType, page, size int32) ([]mixedItem, error) {
	m := h.media
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
			OrderBy: animev1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		if err != nil {
			return nil, err
		}
		return mapMixed(mt, r.Msg.GetPage().GetItems(), shared.CardFromAnime), nil
	case api.MediaTypeDrama:
		r, err := m.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
			OrderBy: dramav1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		if err != nil {
			return nil, err
		}
		return mapMixed(mt, r.Msg.GetPage().GetItems(), shared.CardFromDrama), nil
	case api.MediaTypeMovie:
		r, err := m.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
			OrderBy: moviev1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		if err != nil {
			return nil, err
		}
		return mapMixed(mt, r.Msg.GetPage().GetItems(), shared.CardFromMovie), nil
	case api.MediaTypeAv:
		r, err := m.Av.ListByOrder(ctx, client.NewMediaRequest(ctx, &avv1.ListByOrderRequest{
			OrderBy: avv1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		if err != nil {
			return nil, err
		}
		return mapMixed(mt, r.Msg.GetPage().GetItems(), shared.CardFromAV), nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.ListByOrder(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByOrderRequest{
			OrderBy: uraanimev1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		if err != nil {
			return nil, err
		}
		return mapMixed(mt, r.Msg.GetPage().GetItems(), shared.CardFromUraAnime), nil
	case api.MediaTypeThreed:
		r, err := m.Threed.ListByOrder(ctx, client.NewMediaRequest(ctx, &threedv1.ListByOrderRequest{
			OrderBy: threedv1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		if err != nil {
			return nil, err
		}
		return mapMixed(mt, r.Msg.GetPage().GetItems(), shared.CardFromThreed), nil
	case api.MediaTypeClip:
		r, err := m.Clip.ListByOrder(ctx, client.NewMediaRequest(ctx, &clipv1.ListByOrderRequest{
			OrderBy: clipv1.OrderField_ORDER_FIELD_CREATED_AT, Page: page, PageSize: size}))
		if err != nil {
			return nil, err
		}
		return mapMixed(mt, r.Msg.GetPage().GetItems(), shared.CardFromClip), nil
	}
	// normalizeMixedTypes 已经挡过; 走到这里是白名单与本 switch 不一致 —— 编程错误
	return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("混排缺少 %s 的取数分支", mt))
}

// withSortKeys 是各下游条目共有的两个排序键 (protoc 生成的 getter)。
type withSortKeys interface {
	GetId() int64
	GetCreatedAt() *timestamppb.Timestamp
}

// mapMixed 把某一类的下游条目转成带排序键的 mixedItem。
func mapMixed[T withSortKeys](mt api.MediaType, in []T, toCard func(T) api.MediaCard) []mixedItem {
	out := make([]mixedItem, 0, len(in))
	for _, x := range in {
		out = append(out, mixedItem{card: toCard(x), mediaType: mt, createdAt: x.GetCreatedAt().AsTime(), id: x.GetId()})
	}
	return out
}

// ===== 游标: {"o": {"anime": 12, "movie": 8}} → base64url =====

type mixedCursor struct {
	Offsets map[api.MediaType]int `json:"o"`
}

func encodeMixedCursor(offsets map[api.MediaType]int) string {
	b, err := json.Marshal(mixedCursor{Offsets: offsets})
	if err != nil {
		return "" // 结构固定, 编不出来只可能是运行时坏了; 空串 = 没有下一页, 好过坏游标
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// decodeMixedCursor 坏游标退回第一页 (与 DecodeOffsetCursor 一致), ⛔ 不报错。
func decodeMixedCursor(cursor *string) map[api.MediaType]int {
	out := map[api.MediaType]int{}
	if cursor == nil || *cursor == "" {
		return out
	}
	b, err := base64.RawURLEncoding.DecodeString(*cursor)
	if err != nil {
		return out
	}
	var c mixedCursor
	if json.Unmarshal(b, &c) != nil {
		return out
	}
	for mt, n := range c.Offsets {
		if n > 0 {
			out[mt] = n
		}
	}
	return out
}
