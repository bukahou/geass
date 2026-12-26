package me

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"github.com/bukahou/geass/internal/mediatype"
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

// ListContinueWatching GET /api/v2/me/continue —— 首页那一行"接着看"。
//
// ⇒ history.List 一条固定 RPC; 「没看完」与「不进案头的类型」都交给下游【在数据库里】过滤,
// 分页与 nextCursor 因此准确 (不会出现整页为空却还有下一页)。
//
// 「没看完」= 该作品最近播放的那一集 is_completed = false, 门槛只在 history 一处 (IsCompletedThreshold)。
// ⚠️ 刚点开播 (进度 0) 也算"正在看": /me/playback/started 产出的正是这种记录, 它们要立刻浮到最前。
//
// 按「上一页最后一条」翻页 (同 ListHistory): 翻页途中看完一部它就离开这一行, 又播一部它就排到最前。
//
// domain=private: 私密首页 / 「我的私密」那一行 (需 content:adult) —— 只有私密类型, 在私密空间里出, 不是案头。
func (h *Handler) ListContinueWatching(ctx context.Context, req api.ListContinueWatchingRequestObject) (api.ListContinueWatchingResponseObject, error) {
	// ⭐ 缺省 (案头): 私密空间的观看不进案头 (见 hidePrivateFromFeed)
	types := shared.DownstreamTypesWhere(func(mt api.MediaType) bool { return !hidePrivateFromFeed(mt) })
	if req.Params.Domain != nil && *req.Params.Domain == api.ContentDomainPrivate {
		f, err := shared.ResolveMeDomain(ctx, req.Params.Domain, nil)
		if err != nil {
			return nil, err
		}
		types = f.Set
	}
	pageNo, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	resp, err := h.history.List(ctx, client.NewMediaRequest(ctx, &historyv1.ListRequest{
		Page: pageNo, PageSize: size,
		MediaTypes:     types,
		UnfinishedOnly: true,
		After:          playPositionRequest(shared.DecodeRowCursor(req.Params.Cursor)),
	}))
	if err != nil {
		return nil, err
	}
	page, err := playStatePageOf(ctx, "me.continue", resp.Msg, req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	return api.ListContinueWatching200JSONResponse(page), nil
}

// ListHistory GET /api/v2/me/history —— 全量观看历史。
//
// ⇒ history.List。⭐ 领域 (公开 / 私密, 缺省公开) 与 mediaType 归一后交给下游【在数据库里】过滤,
// 分页准确 (2026-10-11 起; 之前是取回一页再在网关滤掉私密, 一页可能整页为空)。
// ⭐ 按「上一页最后一条」翻页: 列表开着时又播了一部, 它排到最前, 按 offset 取的下一页会重复一条。
func (h *Handler) ListHistory(ctx context.Context, req api.ListHistoryRequestObject) (api.ListHistoryResponseObject, error) {
	f, err := shared.ResolveMeDomain(ctx, req.Params.Domain, req.Params.MediaType)
	if err != nil {
		return nil, err
	}
	pageNo, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	resp, err := h.history.List(ctx, client.NewMediaRequest(ctx, &historyv1.ListRequest{
		MediaType: f.Single, MediaTypes: f.Set, Page: pageNo, PageSize: size,
		After: playPositionRequest(shared.DecodeRowCursor(req.Params.Cursor)),
	}))
	if err != nil {
		return nil, err
	}
	page, err := playStatePageOf(ctx, "me.history", resp.Msg, req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	return api.ListHistory200JSONResponse(page), nil
}

// playStatePageOf 把下游的一页观看记录换成契约的一页 (历史与「接着看」共用)。
//
// 没有作品信息的条目照样在 items 里 (没有 card), 客户端跳过它们。其中这次没取到的由 missing 说缺几部;
// 整页一部都没取到 → 返回失败, ⛔ 不给一页什么都画不出来的记录。
func playStatePageOf(ctx context.Context, where string, resp *historyv1.ListResponse, limit *int, cursor *string) (api.PlayStatePage, error) {
	raw := resp.GetPage().GetItems()
	var fails shared.Failures
	shared.AddUnfetched(ctx, &fails, where, raw)
	fetched := 0
	items := make([]api.PlayState, 0, len(raw))
	for _, it := range raw {
		s, ok := playStateOf(it)
		if !ok {
			continue
		}
		if s.Card != nil {
			fetched++
		}
		items = append(items, s)
	}
	if err := fails.ErrIfEmpty(fetched); err != nil {
		return api.PlayStatePage{}, err
	}
	next := shared.OptStr(shared.NextRowCursor(limit, cursor, len(raw), playPositionOf(resp.GetLast())))
	return api.PlayStatePage{Items: items, NextCursor: next, Missing: fails.Missing()}, nil
}

// playPositionRequest 游标里的位置 → 下游的 after; 没有位置为 nil (下游按 page 取)。
func playPositionRequest(p *shared.RowPosition) *historyv1.ListPosition {
	if p == nil {
		return nil
	}
	return &historyv1.ListPosition{PlayedAt: timestamppb.New(p.SortedAt), Id: p.RowID}
}

// playPositionOf 下游给的这一页最后一条 → 游标里的位置; 没给为 nil。
func playPositionOf(p *historyv1.ListPosition) *shared.RowPosition {
	if p == nil {
		return nil
	}
	return &shared.RowPosition{SortedAt: p.GetPlayedAt().AsTime(), RowID: p.GetId()}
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

// maxPlaybackSeconds 一集最长算一天 (与契约的 maximum 一致)。下游用 int32 收, 更大的数转过去会绕回成不相干的值写进库。
const maxPlaybackSeconds = 24 * 60 * 60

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
	if req.Body.WatchedSeconds > maxPlaybackSeconds || req.Body.TotalSeconds > maxPlaybackSeconds {
		return nil, badRequest("watchedSeconds / totalSeconds 不能超过一天 (86400 秒)")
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
		ResumeSeconds:   shared.SecondsOrNil(resp.Msg.ResumeSeconds),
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
		if mt != mediatype.Anime {
			// ⛔ 下游那条 RPC 只认 anime。让别的类型带 episode 进去会拿到
			// 一个空结果, 而空结果与"真的没看过"无法区分 —— 在这里说清楚。
			return nil, badRequest("episode 仅对 anime 有意义")
		}
		r, err := h.history.GetAnimeEpisodeProgress(ctx, client.NewMediaRequest(ctx,
			&historyv1.GetAnimeEpisodeProgressRequest{AnimeId: req.Params.MediaId, Episode: int32(*req.Params.Episode)}))
		if err != nil {
			return nil, err
		}
		// ⭐ "没看过"是 404 而不是一个进度为 0 的对象 ——
		// 后者会让客户端把"从没打开过"渲染成"看了 0%", 两者在 UI 上不同。
		if item, err = client.EpisodeProgressItemOrError(r.Msg); err != nil {
			return nil, err
		}
	} else {
		r, err := h.history.GetProgress(ctx, client.NewMediaRequest(ctx,
			&historyv1.GetProgressRequest{MediaType: mt, MediaId: req.Params.MediaId}))
		if err != nil {
			return nil, err
		}
		if item, err = client.ProgressItemOrError(mt, r.Msg); err != nil {
			return nil, err
		}
	}

	s, ok := playStateOf(item)
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("没有该作品的观看记录"))
	}
	return api.GetPlaybackProgress200JSONResponse(s), nil
}
