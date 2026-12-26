package browse

import (
	"context"
	"sync"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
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

// libraryPreview 目录页每行显示几张封面。
//
// ⚠️ 它同时是【8 次并发下游调用的 PageSize】—— 改它等于同时改版面与扇出量。
// 2026-09-12 由 3 提到 6 (用户拍板: 客户端一行排 6 列, 3 张只填得满一半)。
//
// ⭐ 体量判断: JSON 从 ~6 KB 到 ~12 KB, gzip 后是 1.5 KB → 3 KB —— 这不是成本所在。
// 真正翻倍的是【封面图请求: 24 → 48 张】, 而每张几十 KB。⇒ 端点这边没问题,
// ⛔ 但客户端不得一次性加载所有行的图, 屏外的行必须懒加载。
const libraryPreview = 6

// GetLibraryOverview GET /api/v2/browse/library — 片库目录, 一次拿全。
//
// ⭐ 固定扇出: 无论调用者是谁, 都并发调同一组 ListByOrder。
// 这是聚合不是分发 —— 硬规则允许。
//
// ⚠️ sections 按调用者权限过滤: 无 content:adult 时成人类型【整段不返回】,
// ⛔ 不能只把 recentCards 清空却留下 count —— 那等于告诉未登录者库里有多少 av。
func (h *Handler) GetLibraryOverview(ctx context.Context, _ api.GetLibraryOverviewRequestObject) (api.GetLibraryOverviewResponseObject, error) {
	var fails shared.Failures
	canAdult, permErr := shared.CheckPermission(ctx, shared.PermContentAdult)
	if permErr != nil {
		// 登录了但权限没查成: 只给公开部分, 并说有一部分没取到。⛔ 不说缺的是哪一类 ——
		// 这时不知道这个人有没有权限, 有与没有的人拿到的必须一样
		fails.AddKind(ctx, "browse.library.permission", api.MissingKindUnspecified, permErr)
	}

	type job struct {
		typ   api.MediaType
		fetch func(context.Context) ([]api.MediaCard, int, error)
	}
	//mediatype:except song -- 音乐以专辑计, 歌曲不另成一段
	jobs := []job{
		{api.MediaTypeAnime, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
				OrderBy: animev1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromAnime(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeDrama, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
				OrderBy: dramav1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromDrama(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeMovie, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
				OrderBy: moviev1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromMovie(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeAlbum, func(ctx context.Context) ([]api.MediaCard, int, error) {
			// ⭐ 新表按【发行日】倒序 (最新发行在前), 与其余类型的"最新入库"口径【刻意不同】。
			//
			// ⚠️ 理由是实测 (2026-09-16): 音乐是重建后一次性导入的, 122 张专辑的
			// created_at 只有 4 个取值, 64 张与 58 张分别挤在两分钟里 ⇒ 按入库时间排
			// 等于按 id 排, "最新"这个词就没有意义了。而 release_date 122 张【无空值】,
			// 是这张表上唯一有区分度的时间。
			r, err := h.media.Music.ListAlbumsByOrder(ctx, client.NewMediaRequest(ctx, &musicv1.ListAlbumsByOrderRequest{
				Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromMusicAlbum(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeAv, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Av.ListByOrder(ctx, client.NewMediaRequest(ctx, &avv1.ListByOrderRequest{
				OrderBy: avv1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromAV(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeUraanime, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.UraAnime.ListByOrder(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByOrderRequest{
				OrderBy: uraanimev1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromUraAnime(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeThreed, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Threed.ListByOrder(ctx, client.NewMediaRequest(ctx, &threedv1.ListByOrderRequest{
				OrderBy: threedv1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromThreed(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeClip, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Clip.ListByOrder(ctx, client.NewMediaRequest(ctx, &clipv1.ListByOrderRequest{
				OrderBy: clipv1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromClip(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
		{api.MediaTypeVoice, func(ctx context.Context) ([]api.MediaCard, int, error) {
			r, err := h.media.Voice.ListByOrder(ctx, client.NewMediaRequest(ctx, &voicev1.ListByOrderRequest{
				OrderBy: voicev1.OrderField_ORDER_FIELD_CREATED_AT, Page: 1, PageSize: libraryPreview}))
			if err != nil {
				return nil, 0, err
			}
			return shared.CardsFromVoice(r.Msg.GetPage().GetItems()), int(r.Msg.GetPage().GetTotal()), nil
		}},
	}

	type res struct {
		cards []api.MediaCard
		count int
		ok    bool
	}
	out := make([]res, len(jobs))
	var (
		wg          sync.WaitGroup
		extras      privateExtras
		publicYears map[api.MediaType][]releaseYearCount
		rules       typeRules
	)
	// ⭐ 各类能不能收藏 / 追、记不记历史, 与各段并行 (见 library_rules.go)
	wg.Add(1)
	go func() {
		defer wg.Done()
		rules = h.fetchTypeRules(ctx)
	}()
	// ⭐ 公开年份柱图对谁都给, 与各段并行 (见 library_years.go)
	wg.Add(1)
	go func() {
		defer wg.Done()
		publicYears = h.fetchYearCountsOf(ctx, publicYearChart.types)
	}()
	if canAdult {
		// ⭐ 与各段并行: 私密分类页头部的数与首页的年份柱图 (见 library_private.go)
		wg.Add(1)
		go func() {
			defer wg.Done()
			extras = h.fetchPrivateExtras(ctx)
		}()
	}
	for i, j := range jobs {
		if shared.IsAdultType(j.typ) && !canAdult {
			continue // ⭐ 整段不返回, ⛔ 不是"返回空 count"
		}
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			cards, n, err := j.fetch(ctx)
			if err != nil {
				// ⚠️ 单类型失败 = 该段省略并在 missing 里说明。目录页少一行好过整页 500 (全都取不到时见 ErrIfEmpty)。
				fails.AddType(ctx, "browse.library.section", j.typ, err)
				return
			}
			out[i] = res{cards: cards, count: n, ok: true}
		}(i, j)
	}
	wg.Wait()

	// ⭐ 片库目录第一行要的是「5 部在追 · 更新 2」—— 契约里 following / updates
	// 两个字段一直声明着却没人填 (上一版的注释写着"第二批 library 上线后填"),
	// 而 library 现在有了。
	// ⚠️ 一次拉全量再按类型分组, ⛔ 不为每个类型各打一次 (那是 8 次往返)。
	following, updates, updatesUnknown := h.followCounts(ctx)

	sections := make([]api.LibrarySection, 0, len(jobs))
	for i, j := range jobs {
		if !out[i].ok {
			continue
		}
		cards := out[i].cards
		sec := api.LibrarySection{
			MediaType:   j.typ,
			Count:       out[i].count,
			RecentCards: &cards,
		}
		// ⛔ 取不到时【省略】而不是发 0 —— 0 会被客户端显示成"你一部都没在追",
		// 那是【错误信息】而不是缺失。⇒ following 为 nil 表示"没问出来"。
		if following != nil {
			n := following[j.typ]
			sec.Following = &n
		}
		if updates != nil && !updatesUnknown[j.typ] {
			n := updates[j.typ]
			sec.Updates = &n
		}
		rules.applyTo(&sec)
		extras.applyTo(&sec)
		sections = append(sections, sec)
	}
	if err := fails.ErrIfEmpty(len(sections)); err != nil {
		return nil, err
	}
	body := api.LibraryOverview{Sections: sections, Missing: fails.Missing()}
	body.PublicUpdates, body.PrivateUpdates = updateTotals(canAdult, updates, updatesUnknown)
	body.PublicYears, body.PrivateYears = libraryYearCharts(canAdult, publicYears, extras.years)
	return api.GetLibraryOverview200JSONResponse{
		Body: body,
		// ⚠️ private 而非 public: 本响应【按调用者权限过滤】——
		// 有 content:adult 的人看到 8 段, 没有的看到 4 段。
		// 若给 public, CDN / 共享缓存会把某一方的结果发给另一方。
		Headers: api.GetLibraryOverview200ResponseHeaders{CacheControl: shared.OptStr("private, max-age=0")},
	}, nil
}

// followCounts 取"每个类型我在追几部 / 几部有更新"。
//
// ⚠️ 取不到的那一个返回 nil —— 调用方据此【省略】这个字段,
// ⛔ 而不是填 0。未登录与"一部都没追"在 UI 上是两回事。
// updatesUnknown = 更新数里这次没取到的那几类 (同样要省略)。
func (h *Handler) followCounts(ctx context.Context) (follows, updates map[api.MediaType]int, updatesUnknown map[api.MediaType]bool) {
	// ⭐ 访客 (免登录浏览) 没有追番数据: 省略字段, ⛔ 不去打注定失败的下游
	if h.lib == nil || client.ForwardedUserID(ctx) == "" {
		return nil, nil, nil
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		// ⚠️ 一个人追的番是几十量级, 取 library 的单页上限 (100) 足够; ⛔ 不分页循环 ——
		// 目录页为一个角标打多次往返不值得。到 100 时这个数是下界。
		r, err := h.lib.ListFollows(ctx, client.NewMediaRequest(ctx,
			&libraryv1.ListFollowsRequest{Page: 1, PageSize: 100}))
		if err != nil {
			shared.LogDegraded(ctx, "browse.library.following", err)
			return
		}
		m := map[api.MediaType]int{}
		for _, f := range r.Msg.GetItems() {
			if mt := shared.ContractMediaType(f.GetMedia().GetMediaType()); mt != "" {
				m[mt]++
			}
		}
		follows = m
	}()
	go func() {
		defer wg.Done()
		r, err := h.lib.ListFollowUpdates(ctx, client.NewMediaRequest(ctx,
			&libraryv1.ListFollowUpdatesRequest{Limit: 200}))
		if err != nil {
			shared.LogDegraded(ctx, "browse.library.updates", err)
			return
		}
		m := map[api.MediaType]int{}
		for _, u := range r.Msg.GetItems() {
			if mt := shared.ContractMediaType(u.GetMedia().GetMediaType()); mt != "" {
				m[mt]++
			}
		}
		unknown := map[api.MediaType]bool{}
		for _, mt := range r.Msg.GetFailedMediaTypes() {
			unknown[shared.ContractMediaType(mt)] = true
		}
		updates, updatesUnknown = m, unknown
	}()
	wg.Wait()
	return follows, updates, updatesUnknown
}
