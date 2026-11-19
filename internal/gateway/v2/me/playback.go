package me

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// hidePrivateFromFeed 报告某类型是否应当【被排除在案头与日记之外】。
//
// # ⭐ 用户 2026-09-08 裁定: 私密空间的观看默认【不进】案头与日记
//
// 理由是产品定位而不是技术: 案头是打开 app 第一眼看到的东西, 那里随时可能
// 出现私密空间的封面是不可接受的 —— 哪怕这台设备只有一个人用。
//
// ⚠️⚠️ 这【不是】权限门禁, 与 content:adult 无关:
// 有权限的人照样看不到它们出现在案头 —— 他要看就进私密空间。
// ⛔ 所以不要把这里改成"按权限决定", 那会让有权限的人的首页又冒出封面来。
//
// ⚠️ 当前【写死】, 不可配置。规范里原本设计的是偏好项
// privateSpace.includeInDiary (默认关), 但 /me/preferences 这一批还没做 ——
// ⇒ 写死等价于"所有人都用默认值", 与设计一致。
// ⛔ 将来加偏好时改的是这一个函数, 不要在各端点里各判一次。
func hidePrivateFromFeed(mt api.MediaType) bool { return shared.IsAdultType(mt) }

// continueMaxPercent 界定"还没看完"。
//
// 上界与下游算 is_completed 的门槛 (90%) 【刻意一致】—— 两处不一致的话,
// 会出现"标着已看完却还留在继续观看里"的条目。
// ⛔ 改这里必须同时改 internal/history 的门槛, 或者干脆改成只看 is_completed。
//
// # ⚠️⚠️ 为什么【没有下界】(2026-09-10 修正)
//
// 原本要求 progressPercent > 0, 于是"刚点开播、还没到第一次进度上报"的作品
// (pct 恒为 0) 被排除。而 /me/playback/started 存在的理由正是"让刚打开的作品
// 立刻浮到最前" —— ⛔ 两者【互相矛盾】: started 产出的记录恰好是当时被排除的那种。
//
// ⚠️ 用户的心智是"我点了播放, 它就该在正在看里", 而不是"进度大不大"。
// ⇒ 判据改成【开始了但没看完】。
const continueMaxPercent = 90.0

// ListContinueWatching GET /api/v2/me/continue —— 首页那一行"接着看"。
//
// ⇒ history.List 一条固定 RPC, 网关侧只做过滤。
//
// ⚠️ 过滤发生在【取回的这一页之内】: 下游 List 没有 is_completed 参数,
// 所以某一页可能整页都是已看完的 ⇒ 本页返回空但 nextCursor 仍在。
// ⛔ 契约里已写明"客户端不要拿空列表当没有更多"。
// 真要修得干净, 是给 history.List 加一个过滤参数 —— 那是下游改动, 留到后续批次。
func (h *Handler) ListContinueWatching(ctx context.Context, req api.ListContinueWatchingRequestObject) (api.ListContinueWatchingResponseObject, error) {
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	resp, err := h.history.List(ctx, client.NewMediaRequest(ctx, &historyv1.ListRequest{
		Page: page, PageSize: size,
	}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetPage().GetItems()
	items := make([]api.PlayState, 0, len(raw))
	for _, it := range raw {
		if it.GetIsCompleted() {
			continue
		}
		// ⚠️ 只卡上界 —— 刚点开播 (pct=0) 的也算"正在看", 见 continueMaxPercent 的说明。
		if it.GetProgressPercent() >= continueMaxPercent {
			continue
		}
		s, ok := playStateOf(it)
		if !ok {
			continue
		}
		// ⭐ 私密空间的观看不进案头 (见 hidePrivateFromFeed)。
		if hidePrivateFromFeed(s.MediaType) {
			continue
		}
		items = append(items, s)
	}
	// ⚠️ nextCursor 按【下游返回的条数】算而不是过滤后的条数 ——
	// 过滤掉多少条不影响下游还有没有下一页。
	return api.ListContinueWatching200JSONResponse{
		Items:      items,
		NextCursor: shared.OptStr(shared.NextCursor(req.Params.Limit, req.Params.Cursor, len(raw))),
	}, nil
}

// ListHistory GET /api/v2/me/history —— 全量观看历史。
//
// ⇒ history.List。⭐ 领域 (公开 / 私密, 缺省公开) 与 mediaType 归一后交给下游【在数据库里】过滤,
// 分页准确 (2026-10-11 起; 之前是取回一页再在网关滤掉私密, 一页可能整页为空)。
func (h *Handler) ListHistory(ctx context.Context, req api.ListHistoryRequestObject) (api.ListHistoryResponseObject, error) {
	f, err := shared.ResolveMeDomain(ctx, req.Params.Domain, req.Params.MediaType)
	if err != nil {
		return nil, err
	}
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	resp, err := h.history.List(ctx, client.NewMediaRequest(ctx, &historyv1.ListRequest{
		MediaType: f.Single, MediaTypes: f.Set, Page: page, PageSize: size,
	}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetPage().GetItems()
	items := make([]api.PlayState, 0, len(raw))
	for _, it := range raw {
		s, ok := playStateOf(it)
		if !ok {
			continue
		}
		items = append(items, s)
	}
	return api.ListHistory200JSONResponse{
		Items:      items,
		NextCursor: shared.OptStr(shared.NextCursor(req.Params.Limit, req.Params.Cursor, len(raw))),
	}, nil
}

// RecordPlaybackStarted POST /api/v2/me/playback/started —— 只更新"最近播放时间"。
//
// ⇒ history.RecordPlay。⛔ 与进度上报分成两个端点, 见契约里的理由。
func (h *Handler) RecordPlaybackStarted(ctx context.Context, req api.RecordPlaybackStartedRequestObject) (api.RecordPlaybackStartedResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("缺少请求体")
	}
	if err := shared.RequireAdult(ctx, req.Body.MediaType); err != nil {
		return nil, err
	}
	mt, err := downstreamType(req.Body.MediaType)
	if err != nil {
		return nil, err
	}
	if _, err := h.history.RecordPlay(ctx, client.NewMediaRequest(ctx, &historyv1.RecordPlayRequest{
		MediaType: mt, MediaId: req.Body.MediaId, Episode: episodeOf(req.Body.Episode),
	})); err != nil {
		return nil, err
	}
	return api.RecordPlaybackStarted204Response{}, nil
}

// UpdatePlaybackProgress PUT /api/v2/me/playback/progress —— 上报进度。
//
// ⇒ history.UpdateProgress。⭐ 百分比与 is_completed 由【下游】算, 原样透出:
// 客户端、网关、下游三处各算一次必然漂移, 而漂移的症状是"进度条与列表标记对不上"。
func (h *Handler) UpdatePlaybackProgress(ctx context.Context, req api.UpdatePlaybackProgressRequestObject) (api.UpdatePlaybackProgressResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("缺少请求体")
	}
	if err := shared.RequireAdult(ctx, req.Body.MediaType); err != nil {
		return nil, err
	}
	mt, err := downstreamType(req.Body.MediaType)
	if err != nil {
		return nil, err
	}
	if req.Body.TotalSeconds <= 0 {
		// ⛔ 让 0 传下去会让下游算出 0 或除零 —— 在这里挡住, 错误信息才说得清。
		return nil, badRequest("totalSeconds 必须大于 0")
	}
	if req.Body.WatchedSeconds < 0 {
		return nil, badRequest("watchedSeconds 不能为负")
	}
	resp, err := h.history.UpdateProgress(ctx, client.NewMediaRequest(ctx, &historyv1.UpdateProgressRequest{
		MediaType:     mt,
		MediaId:       req.Body.MediaId,
		Episode:       episodeOf(req.Body.Episode),
		WatchDuration: int32(req.Body.WatchedSeconds),
		TotalDuration: int32(req.Body.TotalSeconds),
	}))
	if err != nil {
		return nil, err
	}
	return api.UpdatePlaybackProgress200JSONResponse{
		ProgressPercent: resp.Msg.GetProgressPercent(),
		IsCompleted:     resp.Msg.GetIsCompleted(),
	}, nil
}

// GetPlaybackProgress GET /api/v2/me/playback/progress —— 取某作品/某一集的进度。
//
// ⚠️⚠️ 本契约里【唯一一处】"参数决定调哪条下游 RPC"(传 episode 走单集那条)。
// 保留的理由与判据写在契约的 description 里 —— 判据是"下游把同一实体拆成了
// 两个粒度", ⛔ 不是"参数不同就可以分发"。不要把它当先例。
func (h *Handler) GetPlaybackProgress(ctx context.Context, req api.GetPlaybackProgressRequestObject) (api.GetPlaybackProgressResponseObject, error) {
	if err := shared.RequireAdult(ctx, req.Params.MediaType); err != nil {
		return nil, err
	}
	mt, err := downstreamType(req.Params.MediaType)
	if err != nil {
		return nil, err
	}

	var item *historyv1.HistoryItem
	if req.Params.Episode != nil {
		if mt != "anime" {
			// ⛔ 下游那条 RPC 只认 anime。让别的类型带 episode 进去会拿到
			// 一个空结果, 而空结果与"真的没看过"无法区分 —— 在这里说清楚。
			return nil, badRequest("episode 仅对 anime 有意义")
		}
		r, err := h.history.GetAnimeEpisodeProgress(ctx, client.NewMediaRequest(ctx,
			&historyv1.GetAnimeEpisodeProgressRequest{AnimeId: req.Params.MediaId, Episode: int32(*req.Params.Episode)}))
		if err != nil {
			return nil, err
		}
		item = r.Msg.GetItem()
	} else {
		r, err := h.history.GetProgress(ctx, client.NewMediaRequest(ctx,
			&historyv1.GetProgressRequest{MediaType: mt, MediaId: req.Params.MediaId}))
		if err != nil {
			return nil, err
		}
		item = r.Msg.GetItem()
	}

	if item == nil {
		// ⭐ "没看过"是 404 而不是一个进度为 0 的对象 ——
		// 后者会让客户端把"从没打开过"渲染成"看了 0%", 两者在 UI 上不同。
		return nil, connect.NewError(connect.CodeNotFound, errors.New("没有该作品的观看记录"))
	}
	s, ok := playStateOf(item)
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("没有该作品的观看记录"))
	}
	return api.GetPlaybackProgress200JSONResponse(s), nil
}
