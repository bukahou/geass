package detail

import (
	"context"
	"log/slog"
	"sync"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// myState 并发取"我与这部作品的关系": 进度 + 收藏态。
//
// ⚠️ 两次调用【都可能失败】, 失败时整个 myState 省略而不是给默认值 ——
// ⛔ 发一个"进度 0 / 未收藏"会把"查不到"显示成"没看过", 对用户是两件不同的事,
// 而且续播位置错了会直接从头开始放。
//
// ⚠️ 详情本身【不等】这两个调用的成功与否: 看不到自己看到第几分钟,
// 不该让作品打不开。
func (h *Handler) myState(ctx context.Context, mt api.MediaType, id int64) *api.MyMediaState {
	down := shared.DownstreamMediaType(mt)
	if down == "" {
		return nil
	}
	// ⭐ 访客 (免登录浏览): 没有"我", 整个 myState 省略 —— ⛔ 不去打三个注定失败的下游。
	if client.ForwardedUserID(ctx) == "" {
		return nil
	}

	var (
		wg     sync.WaitGroup
		item   *historyv1.HistoryItem
		fav    *bool
		canFav *bool
		follow *bool
		canFol *bool
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		if h.history == nil {
			return
		}
		r, err := h.history.GetProgress(ctx, client.NewMediaRequest(ctx,
			&historyv1.GetProgressRequest{MediaType: down, MediaId: id}))
		if err != nil {
			warnDegraded(ctx, "progress", mt, id, err)
			return
		}
		item = r.Msg.GetItem()
	}()
	// ⭐ 收藏态 + 能不能收藏 —— 与下面的追番同一个模式: 「哪些类型可收藏」只问 favorite,
	//   ⛔ 网关不另抄类型清单。(以前没有这个字段, 音声页显示了一个点了必报 400 的「收藏」)
	go func() {
		defer wg.Done()
		if h.favorite == nil {
			return
		}
		r, err := h.favorite.Check(ctx, client.NewMediaRequest(ctx,
			&favoritev1.CheckRequest{MediaType: down, MediaId: id}))
		if err != nil {
			warnDegraded(ctx, "favorite", mt, id, err)
			return
		}
		c := r.Msg.GetFavoritable()
		canFav = &c
		if c {
			v := r.Msg.GetStatus().GetIsFavorited()
			fav = &v
		}
	}()
	// ⭐ 追番态 + 能不能追 —— 作品页的「在追」按钮要靠它们渲染。
	//
	// ⭐ 「哪些类型可追」只问 library (它的业务规则), ⛔ 网关不另抄一份类型清单:
	//   以前这里有一份, 前端又按自己的理解显示按钮, 结果电影 / AV 上出现了一个点了必报错的「在追」。
	go func() {
		defer wg.Done()
		if h.lib == nil {
			return
		}
		r, err := h.lib.CheckFollows(ctx, client.NewMediaRequest(ctx,
			&libraryv1.CheckFollowsRequest{MediaType: down, MediaIds: []int64{id}}))
		if err != nil {
			warnDegraded(ctx, "follow", mt, id, err)
			return
		}
		c := r.Msg.GetFollowable()
		canFol = &c
		if c {
			v := len(r.Msg.GetFollowedIds()) > 0
			follow = &v
		}
	}()
	wg.Wait()

	if item == nil && canFav == nil && canFol == nil {
		// 三边都没拿到 → 整个省略。
		return nil
	}
	s := &api.MyMediaState{}
	if canFav != nil {
		s.CanFavorite = canFav
	}
	if fav != nil {
		s.IsFavorited = fav
	}
	if canFol != nil {
		s.CanFollow = canFol
	}
	if follow != nil {
		s.IsFollowing = follow
	}
	if item != nil {
		p := item.GetProgressPercent()
		c := item.GetIsCompleted()
		s.ProgressPercent = &p
		s.IsCompleted = &c
		if ep := item.GetEpisode(); ep > 0 {
			v := int(ep)
			s.Episode = &v
		}
		if w := item.GetWatchDuration(); w > 0 {
			v := int(w)
			s.WatchedSeconds = &v
		}
	}
	return s
}

// warnDegraded 个人状态的某一块取不到、按缺失处理时留痕 —— 失败不阻塞作品页, 但不能无声。
// NotFound 是「没有记录」的正常结果 (如从没看过), 不记。
func warnDegraded(ctx context.Context, part string, mt api.MediaType, id int64, err error) {
	code := connect.CodeOf(err)
	if code == connect.CodeNotFound {
		return
	}
	slog.WarnContext(ctx, "作品页个人状态降级: 该部分按缺失处理",
		"part", part, "media_type", string(mt), "media_id", id, "code", code.String(), "err", err)
}
