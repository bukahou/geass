package detail

import (
	"context"
	"sync"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// myState 并发取"我与这部作品的关系": 进度 + 收藏态 + 追番态。
//
// ⭐ 访客 (免登录浏览) 没有"我": 只带「能不能追 / 能不能收藏」两项 (与人无关, 由 library / favorite 回答),
// 作品页据此照常显示两个按钮, 访客点了去登录。⛔ 不查进度, 也不带 isFollowing / isFavorited。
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
	visitor := client.ForwardedUserID(ctx) == ""

	var (
		wg   sync.WaitGroup
		item *historyv1.HistoryItem
		// progressDown: 进度调用【真的失败】才置真。
		// 「没看过」(item 缺失) 与「此类型没有进度」(trackable=false) 是 history 的成功结果, 不算;
		// NotFound 也不算 —— 那是旧版 history 表达「没看过」的方式 (滚动发布期间仍可能遇到)。
		progressDown bool
		fav          *bool
		canFav       *bool
		follow       *bool
		canFol       *bool
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		if h.history == nil || visitor {
			return
		}
		r, err := h.history.GetProgress(ctx, client.NewMediaRequest(ctx,
			&historyv1.GetProgressRequest{MediaType: down, MediaId: id}))
		if err != nil {
			shared.LogDegraded(ctx, "detail.myState.progress", err, "media_type", string(mt), "media_id", id)
			progressDown = connect.CodeOf(err) != connect.CodeNotFound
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
			shared.LogDegraded(ctx, "detail.myState.favorite", err, "media_type", string(mt), "media_id", id)
			return
		}
		c := r.Msg.GetFavoritable()
		canFav = &c
		if c && !visitor {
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
			shared.LogDegraded(ctx, "detail.myState.follow", err, "media_type", string(mt), "media_id", id)
			return
		}
		c := r.Msg.GetFollowable()
		canFol = &c
		if c && !visitor {
			v := len(r.Msg.GetFollowedIds()) > 0
			follow = &v
		}
	}()
	wg.Wait()

	if item == nil && canFav == nil && canFol == nil && !progressDown {
		// 三边都没拿到、也没有要告诉客户端的故障 → 整个省略。
		return nil
	}
	s := &api.MyMediaState{}
	// ⭐ 进度取不到要明说: 客户端据此暂停上报, ⛔ 否则从头播放的位置会覆盖库里的真实进度
	if progressDown {
		v := true
		s.ProgressUnavailable = &v
	}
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
