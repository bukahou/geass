package detail

import (
	"context"
	"sync"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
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
	if down == "" || h.history == nil || h.favorite == nil {
		return nil
	}

	var (
		wg   sync.WaitGroup
		item *historyv1.HistoryItem
		fav  *bool
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		r, err := h.history.GetProgress(ctx, client.NewMediaRequest(ctx,
			&historyv1.GetProgressRequest{MediaType: down, MediaId: id}))
		if err != nil {
			return
		}
		item = r.Msg.GetItem()
	}()
	go func() {
		defer wg.Done()
		r, err := h.favorite.Check(ctx, client.NewMediaRequest(ctx,
			&favoritev1.CheckRequest{MediaType: down, MediaId: id}))
		if err != nil {
			return
		}
		v := r.Msg.GetStatus().GetIsFavorited()
		fav = &v
	}()
	wg.Wait()

	if item == nil && fav == nil {
		// 两边都没拿到 → 整个省略。
		return nil
	}
	s := &api.MyMediaState{}
	if fav != nil {
		s.IsFavorited = fav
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
