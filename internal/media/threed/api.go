package threed

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 ThreedService 的 gRPC handler 层。
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: 确保实现了 ThreedServiceHandler 全部方法。
var _ threedv1connect.ThreedServiceHandler = (*API)(nil)

// ============ 单条 / 批量 ============

func (a *API) GetByID(ctx context.Context, req *connect.Request[threedv1.GetByIDRequest]) (*connect.Response[threedv1.GetByIDResponse], error) {
	d, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if d == nil {
		return nil, notFound("threed")
	}
	return connect.NewResponse(&threedv1.GetByIDResponse{Detail: threedDetailToProto(d)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[threedv1.ListByIDsRequest]) (*connect.Response[threedv1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.ListByIDsResponse{Items: threedsToProto(items)}), nil
}

// ============ 分页列表 ============

func (a *API) ListAll(ctx context.Context, req *connect.Request[threedv1.ListAllRequest]) (*connect.Response[threedv1.ListAllResponse], error) {
	p, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.ListAllResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[threedv1.ListByOrderRequest]) (*connect.Response[threedv1.ListByOrderResponse], error) {
	p, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.ListByOrderResponse{Page: pageToProto(p)}), nil
}

// ============ 搜索 ============

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[threedv1.SearchByKeywordRequest]) (*connect.Response[threedv1.SearchByKeywordResponse], error) {
	p, err := a.svc.SearchByKeyword(ctx, req.Msg.GetKeyword(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.SearchByKeywordResponse{Page: pageToProto(p)}), nil
}

// ============ 维度筛选 ============

func (a *API) ListByStudio(ctx context.Context, req *connect.Request[threedv1.ListByStudioRequest]) (*connect.Response[threedv1.ListByStudioResponse], error) {
	p, err := a.svc.ListByStudio(ctx, req.Msg.GetStudio(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.ListByStudioResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListBySeries(ctx context.Context, req *connect.Request[threedv1.ListBySeriesRequest]) (*connect.Response[threedv1.ListBySeriesResponse], error) {
	p, err := a.svc.ListBySeries(ctx, req.Msg.GetSeries(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.ListBySeriesResponse{Page: pageToProto(p)}), nil
}

// ============ 标签筛选 ============

func (a *API) ListByTags(ctx context.Context, req *connect.Request[threedv1.ListByTagsRequest]) (*connect.Response[threedv1.ListByTagsResponse], error) {
	p, err := a.svc.ListByTags(ctx, req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.ListByTagsResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedTagIDs(ctx context.Context, req *connect.Request[threedv1.ListUsedTagIDsRequest]) (*connect.Response[threedv1.ListUsedTagIDsResponse], error) {
	ids, err := a.svc.ListUsedTagIDs(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.ListUsedTagIDsResponse{TagIds: ids}), nil
}

// ============ Tag ID ============

// ============ 统计变更 ============

func (a *API) IncrementViewCount(ctx context.Context, req *connect.Request[threedv1.IncrementViewCountRequest]) (*connect.Response[threedv1.IncrementViewCountResponse], error) {
	if err := a.svc.IncrementViewCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.IncrementViewCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[threedv1.IncrementFavoriteCountRequest]) (*connect.Response[threedv1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[threedv1.DecrementFavoriteCountRequest]) (*connect.Response[threedv1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.DecrementFavoriteCountResponse{}), nil
}

// ============ helpers ============

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}

func notFound(resource string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(resource+" 未找到"))
}

// ListUsedTagCounts 在用标签 + 作品数, 按 count 倒序 —— 片库按标签分段用。
//
// ⚠️ 出参是 tag_id、count 与配图; 名字由网关经 tag 服务解析 (守模块边界)。
func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[threedv1.ListUsedTagCountsRequest]) (*connect.Response[threedv1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*threedv1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &threedv1.TagCount{TagId: r.TagID, Count: int32(r.Count), ImageUrl: r.Image})
	}
	return connect.NewResponse(&threedv1.ListUsedTagCountsResponse{Items: items}), nil
}

// ============ 维度统计 ============

func (a *API) ListFacetStats(ctx context.Context, req *connect.Request[threedv1.ListFacetStatsRequest]) (*connect.Response[threedv1.ListFacetStatsResponse], error) {
	m := req.Msg
	order, err := shared.FacetOrderFromProto(m.GetOrder())
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	stats, err := a.svc.ListFacetStats(ctx, shared.DimFromProto(m.GetDim()), m.GetKeyword(), int(m.GetLimit()), order)
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&threedv1.ListFacetStatsResponse{Items: shared.FacetStatsToProto(stats)}), nil
}

func (a *API) GetFacetSummary(ctx context.Context, req *connect.Request[threedv1.GetFacetSummaryRequest]) (*connect.Response[threedv1.GetFacetSummaryResponse], error) {
	sum, err := a.svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimFromProto(req.Msg.GetDim()), Value: req.Msg.GetValue(), TagIDs: req.Msg.GetTagIds()})
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&threedv1.GetFacetSummaryResponse{Summary: shared.FacetSummaryToProto(sum)}), nil
}

func (a *API) ListReleaseYearCounts(ctx context.Context, _ *connect.Request[threedv1.ListReleaseYearCountsRequest]) (*connect.Response[threedv1.ListReleaseYearCountsResponse], error) {
	items, err := a.svc.ListReleaseYearCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.ListReleaseYearCountsResponse{Items: shared.YearCountsToProto(items)}), nil
}

// ============ 组合筛选 ============

// ListByFilter 组合筛选: 条件在本类做不到 → InvalidArgument。
func (a *API) ListByFilter(ctx context.Context, req *connect.Request[threedv1.ListByFilterRequest]) (*connect.Response[threedv1.ListByFilterResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByFilter(ctx, shared.FilterFromProto(m.GetFilter()), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, shared.FilterRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&threedv1.ListByFilterResponse{Page: pageToProto(p)}), nil
}

// GetFilterCounts 组合筛选各选项的作品数。
func (a *API) GetFilterCounts(ctx context.Context, _ *connect.Request[threedv1.GetFilterCountsRequest]) (*connect.Response[threedv1.GetFilterCountsResponse], error) {
	c, err := a.svc.GetFilterCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&threedv1.GetFilterCountsResponse{Counts: shared.FilterCountsToProto(c)}), nil
}
