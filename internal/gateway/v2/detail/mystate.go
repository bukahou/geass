package detail

import (
	"context"
	"sync"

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

	var (
		wg     sync.WaitGroup
		item   *historyv1.HistoryItem
		fav    *bool
		follow *bool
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
			return
		}
		item = r.Msg.GetItem()
	}()
	go func() {
		defer wg.Done()
		if h.favorite == nil {
			return
		}
		r, err := h.favorite.Check(ctx, client.NewMediaRequest(ctx,
			&favoritev1.CheckRequest{MediaType: down, MediaId: id}))
		if err != nil {
			return
		}
		v := r.Msg.GetStatus().GetIsFavorited()
		fav = &v
	}()
	// ⭐ 追番态 —— 作品页那个"追 ✓"按钮要靠它渲染。
	//
	// ⚠️ 只对【可追】的类型问 library: 电影与专辑不可追, 问了必然是 false,
	// ⛔ 而多打一次下游只为拿一个必然的答案是浪费。
	go func() {
		defer wg.Done()
		if h.lib == nil || !followable(mt) {
			return
		}
		r, err := h.lib.CheckFollows(ctx, client.NewMediaRequest(ctx,
			&libraryv1.CheckFollowsRequest{MediaType: down, MediaIds: []int64{id}}))
		if err != nil {
			return
		}
		v := len(r.Msg.GetFollowedIds()) > 0
		follow = &v
	}()
	wg.Wait()

	if item == nil && fav == nil && follow == nil {
		// 两边都没拿到 → 整个省略。
		return nil
	}
	s := &api.MyMediaState{}
	if fav != nil {
		s.IsFavorited = fav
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

// followableTypes 可追的类型 —— 与 library 服务的同名表保持一致。
//
// ⚠️ 这里重复声明是因为 gateway 不得 import library 的 internal 包。
// ⛔ 两处不一致的症状是"作品页多打一次下游拿回一个必然的 false",
// 或者反过来"能追的类型上不显示追番态" —— 后者是用户可见的。
var followableTypes = map[api.MediaType]bool{
	api.MediaTypeAnime: true, api.MediaTypeDrama: true,
	api.MediaTypeUraanime: true, api.MediaTypeThreed: true, api.MediaTypeClip: true,
}

func followable(mt api.MediaType) bool { return followableTypes[mt] }
