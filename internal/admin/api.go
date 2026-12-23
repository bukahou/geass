package admin

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/pkg/identity"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// MetadataKeyPermissions 与 gateway 注入的 header 对齐。
//
// ⚠️ 值是【逗号分隔】的权限串。gateway 在门禁时已经查过一次权限,
// 顺手注入下来, 免得每个下游各查一次。
const MetadataKeyPermissions = "X-User-Permissions"

// 本服务要求的权限。⛔ 不 import user 包 —— L1 服务互不 import 是本仓铁律,
// 两个字符串常量不值得破例。⚠️ 值必须与 user/model 的常量一致,
// 对不上的后果是【门禁静默失效】(永远不命中 = 永远拒绝, 会被立刻发现;
// 但若拼成了某个恰好存在的权限, 就是越权)。
const (
	permUserManage = "user:manage"
	permAll        = "*"
)

// API 实现 AdminService 的 Connect handler。
type API struct {
	svc     *Service
	reports *ReportService
	works   *WorkService
	quality *QualityService
	edits   *WorkEditService
}

func NewAPI(svc *Service, reports *ReportService, works *WorkService, quality *QualityService, edits *WorkEditService) *API {
	return &API{svc: svc, reports: reports, works: works, quality: quality, edits: edits}
}

// requireAdmin 是纵深防御: gateway 的 RESTAdminPrefixes 已按前缀门禁,
// 但 admin 服务读的是全站数据, 多验一层的成本远低于门禁配置失误的代价。
func requireAdmin[T any](req *connect.Request[T]) error {
	raw := req.Header().Get(MetadataKeyPermissions)
	// ⚠️ 空串 = 没有任何权限 = 拒绝。⛔ 不得把"header 缺失"当成"跳过检查" ——
	// 那会让一个忘了注入的 gateway 配置变成全站越权。
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == permUserManage || p == permAll {
			return nil
		}
	}
	return connect.NewError(connect.CodePermissionDenied, errors.New("需要 user:manage 权限"))
}

func (a *API) GetDashboard(ctx context.Context, req *connect.Request[adminv1.GetDashboardRequest]) (*connect.Response[adminv1.GetDashboardResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	d, err := a.svc.Dashboard(ctx, int(req.Msg.RecentLimit))
	if err != nil {
		return nil, rpcerror.Internal(ctx, err)
	}
	resp := &adminv1.GetDashboardResponse{
		UserTotal:     d.Totals.Users,
		FavoriteTotal: d.Totals.Favorites,
		HistoryTotal:  d.Totals.History,
	}
	for _, s := range d.MediaStats {
		resp.MediaStats = append(resp.MediaStats, &adminv1.MediaTypeStat{
			MediaType: s.MediaType, TotalItems: s.TotalItems,
			ViewCountSum: s.ViewSum, FavoriteCountSum: s.FavoriteSum,
		})
	}
	for _, r := range d.Recent {
		resp.RecentItems = append(resp.RecentItems, &adminv1.RecentItem{
			MediaType: r.MediaType, Id: r.ID, Title: r.Title,
			CreatedAt: timestamppb.New(r.CreatedAt),
		})
	}
	return connect.NewResponse(resp), nil
}

func (a *API) GetWatchTrend(ctx context.Context, req *connect.Request[adminv1.GetWatchTrendRequest]) (*connect.Response[adminv1.GetWatchTrendResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	rows, err := a.svc.WatchTrend(ctx, int(req.Msg.Days), req.Msg.MediaType)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	resp := &adminv1.GetWatchTrendResponse{}
	for _, r := range rows {
		resp.Points = append(resp.Points, &adminv1.TrendPoint{
			Date: r.Date, PlayCount: r.PlayCount, ActiveUsers: r.ActiveUsers,
		})
	}
	return connect.NewResponse(resp), nil
}

// rankOrderNames 把 proto enum 翻译回 service 层的字符串口径。
var rankOrderNames = map[adminv1.RankOrder]string{
	adminv1.RankOrder_RANK_ORDER_UNSPECIFIED: "view",
	adminv1.RankOrder_RANK_ORDER_VIEW:        "view",
	adminv1.RankOrder_RANK_ORDER_FAVORITE:    "favorite",
	adminv1.RankOrder_RANK_ORDER_CONVERSION:  "conversion",
}

func (a *API) ListContentRanking(ctx context.Context, req *connect.Request[adminv1.ListContentRankingRequest]) (*connect.Response[adminv1.ListContentRankingResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	items, err := a.svc.ContentRanking(ctx, req.Msg.MediaType, rankOrderNames[req.Msg.Order], int(req.Msg.Limit))
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	resp := &adminv1.ListContentRankingResponse{}
	for _, it := range items {
		resp.Items = append(resp.Items, &adminv1.RankedItem{
			Id: it.ID, Title: it.Title, CoverUrl: it.CoverURL,
			ViewCount: it.ViewCount, FavoriteCount: it.FavoriteCount, Conversion: it.Conversion,
		})
	}
	return connect.NewResponse(resp), nil
}

func (a *API) ListTagHeat(ctx context.Context, req *connect.Request[adminv1.ListTagHeatRequest]) (*connect.Response[adminv1.ListTagHeatResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	rows, err := a.svc.TagHeat(ctx, req.Msg.MediaType)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	resp := &adminv1.ListTagHeatResponse{}
	for _, r := range rows {
		resp.Tags = append(resp.Tags, &adminv1.TagHeat{
			TagId: r.TagID, TagName: r.TagName, ItemCount: r.ItemCount,
			WatchedItemCount: r.WatchedItemCount, PlayCount: r.PlayCount,
		})
	}
	return connect.NewResponse(resp), nil
}

func (a *API) GetWatchDepth(ctx context.Context, req *connect.Request[adminv1.GetWatchDepthRequest]) (*connect.Response[adminv1.GetWatchDepthResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	d, err := a.svc.WatchDepth(ctx, req.Msg.MediaType)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	resp := &adminv1.GetWatchDepthResponse{
		Completion: &adminv1.CompletionStat{
			Completed: d.Completion.Completed,
			AboveHalf: d.Completion.AboveHalf,
			BelowHalf: d.Completion.BelowHalf,
		},
	}
	for _, c := range d.Coverage {
		resp.Coverage = append(resp.Coverage, &adminv1.CoverageStat{
			MediaType: c.MediaType, TotalItems: c.TotalItems, WatchedItems: c.WatchedItems,
		})
	}
	for _, e := range d.EpisodeDrop {
		resp.EpisodeDrop = append(resp.EpisodeDrop, &adminv1.EpisodeDropPoint{
			Episode: e.Episode, PlayCount: e.PlayCount,
		})
	}
	return connect.NewResponse(resp), nil
}

func (a *API) ListUserActivity(ctx context.Context, req *connect.Request[adminv1.ListUserActivityRequest]) (*connect.Response[adminv1.ListUserActivityResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	rows, err := a.svc.UserActivity(ctx)
	if err != nil {
		return nil, rpcerror.Internal(ctx, err)
	}
	resp := &adminv1.ListUserActivityResponse{}
	for _, r := range rows {
		u := &adminv1.UserActivity{
			UserId:   r.UserID,
			Username: r.Username,
			// ⭐ 空串 → 空数组而不是 [""] —— strings.Split("", ",") 返回 [""],
			// 那会让"没有任何权限"看起来像"有一个名为空串的权限"。
			Permissions: splitPerms(r.Permissions),
			Status:      r.Status,
			LoginCount:  r.LoginCount, HistoryCount: r.HistoryCount, FavoriteCount: r.FavoriteCount,
		}
		if r.LastLoginAt != nil {
			u.LastLoginAt = timestamppb.New(*r.LastLoginAt)
		}
		if r.LastPlayedAt != nil {
			u.LastPlayedAt = timestamppb.New(*r.LastPlayedAt)
		}
		resp.Users = append(resp.Users, u)
	}
	return connect.NewResponse(resp), nil
}

func (a *API) GetCacheStatus(ctx context.Context, req *connect.Request[adminv1.GetCacheStatusRequest]) (*connect.Response[adminv1.GetCacheStatusResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	st, err := a.svc.CacheStatus(ctx)
	if err != nil {
		return nil, rpcerror.Internal(ctx, err)
	}
	return connect.NewResponse(&adminv1.GetCacheStatusResponse{
		Available: st.Available, MediaKeyCount: st.MediaKeyCount,
		KeyspaceHits: st.Hits, KeyspaceMisses: st.Misses,
	}), nil
}

func (a *API) PurgeMediaCache(ctx context.Context, req *connect.Request[adminv1.PurgeMediaCacheRequest]) (*connect.Response[adminv1.PurgeMediaCacheResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	n, err := a.svc.PurgeMediaCache(ctx, req.Msg.Resource)
	if err != nil {
		if errors.Is(err, ErrCacheUnavailable) {
			return nil, connect.NewError(connect.CodeUnavailable, err)
		}
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	// 审计: 谁清了哪类缓存、删了多少 (resource 为空 = 整个 media 缓存)
	slog.InfoContext(ctx, "审计: 清除媒体缓存",
		"event", "media_cache.purged", "operator_id", req.Header().Get(identity.HeaderUserID),
		"resource", req.Msg.Resource, "deleted_keys", n)
	return connect.NewResponse(&adminv1.PurgeMediaCacheResponse{DeletedKeys: n}), nil
}

// splitPerms 把 GROUP_CONCAT 的逗号串切成权限数组。
//
// ⚠️ 空串必须切成【空数组】而不是 [""]:
// strings.Split("", ",") 返回的是 [""], 那会让「没有任何权限」在契约里
// 长得像「有一个名字是空串的权限」—— 而下游若拿它做 Has("") 判定就出事了。
func splitPerms(raw string) []string {
	if raw == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
