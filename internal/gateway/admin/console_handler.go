// console_handler.go: 管理后台 (admin console) 的 BFF api 层。
//
// 与 handler.go 的分工:
//   - handler.go       人员管理 (下游 = user 服务), 早于 admin 服务存在
//   - console_handler  分析/运维 (下游 = admin 服务, CQRS 读侧)
//
// 本层只做 DTO 映射: 分析口径 (转化率/完播分档) 全在 admin 服务, 见 CLAUDE.md #11。
package admin

import (
	"context"

	adminv1 "github.com/bukahou/geass-v3/gen/admin/v1"
	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

func (h *Handler) AdminDashboard(ctx context.Context, request api.AdminDashboardRequestObject) (api.AdminDashboardResponseObject, error) {
	req := &adminv1.GetDashboardRequest{}
	if request.Body != nil && request.Body.RecentLimit != nil {
		req.RecentLimit = *request.Body.RecentLimit
	}
	resp, err := h.adminClient.GetDashboard(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	out := api.AdminDashboard200JSONResponse{
		UserTotal:     resp.Msg.UserTotal,
		FavoriteTotal: resp.Msg.FavoriteTotal,
		HistoryTotal:  resp.Msg.HistoryTotal,
		MediaStats:    []api.AdminMediaTypeStat{},
		RecentItems:   []api.AdminRecentItem{},
	}
	for _, s := range resp.Msg.MediaStats {
		out.MediaStats = append(out.MediaStats, api.AdminMediaTypeStat{
			MediaType: s.MediaType, TotalItems: s.TotalItems,
			ViewCountSum: s.ViewCountSum, FavoriteCountSum: s.FavoriteCountSum,
		})
	}
	for _, r := range resp.Msg.RecentItems {
		item := api.AdminRecentItem{MediaType: r.MediaType, Id: r.Id, Title: r.Title}
		if r.CreatedAt != nil {
			t := r.CreatedAt.AsTime()
			item.CreatedAt = &t
		}
		out.RecentItems = append(out.RecentItems, item)
	}
	return out, nil
}

func (h *Handler) AdminWatchTrend(ctx context.Context, request api.AdminWatchTrendRequestObject) (api.AdminWatchTrendResponseObject, error) {
	req := &adminv1.GetWatchTrendRequest{}
	if request.Body != nil {
		if request.Body.Days != nil {
			req.Days = *request.Body.Days
		}
		if request.Body.MediaType != nil {
			req.MediaType = *request.Body.MediaType
		}
	}
	resp, err := h.adminClient.GetWatchTrend(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	out := api.AdminWatchTrend200JSONResponse{Points: []api.AdminTrendPoint{}}
	for _, p := range resp.Msg.Points {
		out.Points = append(out.Points, api.AdminTrendPoint{
			Date: p.Date, PlayCount: p.PlayCount, ActiveUsers: p.ActiveUsers,
		})
	}
	return out, nil
}

// rankOrderValues 把 REST 的字符串排序维度翻译成 proto enum。
var rankOrderValues = map[string]adminv1.RankOrder{
	"view":       adminv1.RankOrder_RANK_ORDER_VIEW,
	"favorite":   adminv1.RankOrder_RANK_ORDER_FAVORITE,
	"conversion": adminv1.RankOrder_RANK_ORDER_CONVERSION,
}

func (h *Handler) AdminContentRanking(ctx context.Context, request api.AdminContentRankingRequestObject) (api.AdminContentRankingResponseObject, error) {
	req := &adminv1.ListContentRankingRequest{MediaType: request.Body.MediaType}
	if request.Body.Order != nil {
		req.Order = rankOrderValues[string(*request.Body.Order)]
	}
	if request.Body.Limit != nil {
		req.Limit = *request.Body.Limit
	}
	resp, err := h.adminClient.ListContentRanking(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	out := api.AdminContentRanking200JSONResponse{Items: []api.AdminRankedItem{}}
	for _, it := range resp.Msg.Items {
		item := api.AdminRankedItem{
			Id: it.Id, Title: it.Title,
			ViewCount: it.ViewCount, FavoriteCount: it.FavoriteCount, Conversion: it.Conversion,
		}
		if it.CoverUrl != "" {
			cu := it.CoverUrl
			item.CoverUrl = &cu
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (h *Handler) AdminTagHeat(ctx context.Context, request api.AdminTagHeatRequestObject) (api.AdminTagHeatResponseObject, error) {
	resp, err := h.adminClient.ListTagHeat(ctx, client.NewMediaRequest(ctx,
		&adminv1.ListTagHeatRequest{MediaType: request.Body.MediaType}))
	if err != nil {
		return nil, err
	}
	out := api.AdminTagHeat200JSONResponse{Tags: []api.AdminTagHeatItem{}}
	for _, t := range resp.Msg.Tags {
		out.Tags = append(out.Tags, api.AdminTagHeatItem{
			TagId: t.TagId, TagName: t.TagName, ItemCount: t.ItemCount,
			WatchedItemCount: t.WatchedItemCount, PlayCount: t.PlayCount,
		})
	}
	return out, nil
}

func (h *Handler) AdminWatchDepth(ctx context.Context, request api.AdminWatchDepthRequestObject) (api.AdminWatchDepthResponseObject, error) {
	req := &adminv1.GetWatchDepthRequest{}
	if request.Body != nil && request.Body.MediaType != nil {
		req.MediaType = *request.Body.MediaType
	}
	resp, err := h.adminClient.GetWatchDepth(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	out := api.AdminWatchDepth200JSONResponse{
		Coverage:    []api.AdminCoverageStat{},
		EpisodeDrop: []api.AdminEpisodeDropPoint{},
	}
	if c := resp.Msg.Completion; c != nil {
		out.Completion = api.AdminCompletionStat{
			Completed: c.Completed, AboveHalf: c.AboveHalf, BelowHalf: c.BelowHalf,
		}
	}
	for _, c := range resp.Msg.Coverage {
		out.Coverage = append(out.Coverage, api.AdminCoverageStat{
			MediaType: c.MediaType, TotalItems: c.TotalItems, WatchedItems: c.WatchedItems,
		})
	}
	for _, e := range resp.Msg.EpisodeDrop {
		out.EpisodeDrop = append(out.EpisodeDrop, api.AdminEpisodeDropPoint{
			Episode: e.Episode, PlayCount: e.PlayCount,
		})
	}
	return out, nil
}

func (h *Handler) AdminUserActivity(ctx context.Context, request api.AdminUserActivityRequestObject) (api.AdminUserActivityResponseObject, error) {
	resp, err := h.adminClient.ListUserActivity(ctx, client.NewMediaRequest(ctx, &adminv1.ListUserActivityRequest{}))
	if err != nil {
		return nil, err
	}
	out := api.AdminUserActivity200JSONResponse{Users: []api.AdminUserActivity{}}
	for _, u := range resp.Msg.Users {
		item := api.AdminUserActivity{
			UserId: parseUUID(u.UserId), Username: u.Username, Permissions: emptyIfNil(u.Permissions), Status: u.Status,
			LoginCount: u.LoginCount, HistoryCount: u.HistoryCount, FavoriteCount: u.FavoriteCount,
		}
		if u.LastLoginAt != nil {
			t := u.LastLoginAt.AsTime()
			item.LastLoginAt = &t
		}
		if u.LastPlayedAt != nil {
			t := u.LastPlayedAt.AsTime()
			item.LastPlayedAt = &t
		}
		out.Users = append(out.Users, item)
	}
	return out, nil
}

func (h *Handler) AdminCacheStatus(ctx context.Context, request api.AdminCacheStatusRequestObject) (api.AdminCacheStatusResponseObject, error) {
	resp, err := h.adminClient.GetCacheStatus(ctx, client.NewMediaRequest(ctx, &adminv1.GetCacheStatusRequest{}))
	if err != nil {
		return nil, err
	}
	return api.AdminCacheStatus200JSONResponse{
		Available:      resp.Msg.Available,
		MediaKeyCount:  resp.Msg.MediaKeyCount,
		KeyspaceHits:   resp.Msg.KeyspaceHits,
		KeyspaceMisses: resp.Msg.KeyspaceMisses,
	}, nil
}

func (h *Handler) PurgeMediaCache(ctx context.Context, request api.PurgeMediaCacheRequestObject) (api.PurgeMediaCacheResponseObject, error) {
	req := &adminv1.PurgeMediaCacheRequest{}
	if request.Body != nil && request.Body.Resource != nil {
		req.Resource = *request.Body.Resource
	}
	resp, err := h.adminClient.PurgeMediaCache(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	return api.PurgeMediaCache200JSONResponse{DeletedKeys: resp.Msg.DeletedKeys}, nil
}
