package clip

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	"github.com/bukahou/geass/gen/media/clip/v1/clipv1connect"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 ClipService 的 gRPC handler 层。
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: 确保实现了 ClipServiceHandler 全部方法。
var _ clipv1connect.ClipServiceHandler = (*API)(nil)

// ============ 单条 / 批量 ============

func (a *API) GetByID(ctx context.Context, req *connect.Request[clipv1.GetByIDRequest]) (*connect.Response[clipv1.GetByIDResponse], error) {
	d, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if d == nil {
		return nil, notFound("clip")
	}
	return connect.NewResponse(&clipv1.GetByIDResponse{Detail: clipDetailToProto(d)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[clipv1.ListByIDsRequest]) (*connect.Response[clipv1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.ListByIDsResponse{Items: clipsToProto(items)}), nil
}

// ============ 分页列表 ============

func (a *API) ListAll(ctx context.Context, req *connect.Request[clipv1.ListAllRequest]) (*connect.Response[clipv1.ListAllResponse], error) {
	p, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.ListAllResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[clipv1.ListByOrderRequest]) (*connect.Response[clipv1.ListByOrderResponse], error) {
	p, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.ListByOrderResponse{Page: pageToProto(p)}), nil
}

// ============ 搜索 ============

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[clipv1.SearchByKeywordRequest]) (*connect.Response[clipv1.SearchByKeywordResponse], error) {
	p, err := a.svc.SearchByKeyword(ctx, req.Msg.GetKeyword(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.SearchByKeywordResponse{Page: pageToProto(p)}), nil
}

// ============ 标签筛选 ============

func (a *API) ListByTags(ctx context.Context, req *connect.Request[clipv1.ListByTagsRequest]) (*connect.Response[clipv1.ListByTagsResponse], error) {
	p, err := a.svc.ListByTags(ctx, req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.ListByTagsResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedTagIDs(ctx context.Context, req *connect.Request[clipv1.ListUsedTagIDsRequest]) (*connect.Response[clipv1.ListUsedTagIDsResponse], error) {
	ids, err := a.svc.ListUsedTagIDs(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.ListUsedTagIDsResponse{TagIds: ids}), nil
}

// ============ 演员筛选 (clip 独有) ============

func (a *API) ListByActor(ctx context.Context, req *connect.Request[clipv1.ListByActorRequest]) (*connect.Response[clipv1.ListByActorResponse], error) {
	p, err := a.svc.ListByActor(ctx, req.Msg.GetActor(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.ListByActorResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedActors(ctx context.Context, req *connect.Request[clipv1.ListUsedActorsRequest]) (*connect.Response[clipv1.ListUsedActorsResponse], error) {
	actors, err := a.svc.ListUsedActors(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.ListUsedActorsResponse{Actors: actors}), nil
}

// ============ Tag ID ============

// ============ 统计变更 ============

func (a *API) IncrementViewCount(ctx context.Context, req *connect.Request[clipv1.IncrementViewCountRequest]) (*connect.Response[clipv1.IncrementViewCountResponse], error) {
	if err := a.svc.IncrementViewCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.IncrementViewCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[clipv1.IncrementFavoriteCountRequest]) (*connect.Response[clipv1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[clipv1.DecrementFavoriteCountRequest]) (*connect.Response[clipv1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.DecrementFavoriteCountResponse{}), nil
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
func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[clipv1.ListUsedTagCountsRequest]) (*connect.Response[clipv1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*clipv1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &clipv1.TagCount{TagId: r.TagID, Count: int32(r.Count), ImageUrl: r.Image})
	}
	return connect.NewResponse(&clipv1.ListUsedTagCountsResponse{Items: items}), nil
}

// ============ 维度统计 ============

func (a *API) ListFacetStats(ctx context.Context, req *connect.Request[clipv1.ListFacetStatsRequest]) (*connect.Response[clipv1.ListFacetStatsResponse], error) {
	m := req.Msg
	order, err := shared.FacetOrderFromProto(m.GetOrder())
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	stats, err := a.svc.ListFacetStats(ctx, shared.DimFromProto(m.GetDim()), m.GetKeyword(), int(m.GetLimit()), order)
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&clipv1.ListFacetStatsResponse{Items: shared.FacetStatsToProto(stats)}), nil
}

func (a *API) GetFacetSummary(ctx context.Context, req *connect.Request[clipv1.GetFacetSummaryRequest]) (*connect.Response[clipv1.GetFacetSummaryResponse], error) {
	sum, err := a.svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimFromProto(req.Msg.GetDim()), Value: req.Msg.GetValue(), TagIDs: req.Msg.GetTagIds()})
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&clipv1.GetFacetSummaryResponse{Summary: shared.FacetSummaryToProto(sum)}), nil
}

// ============ 组合筛选 ============

// ListByFilter 组合筛选: 条件在本类做不到 → InvalidArgument。
func (a *API) ListByFilter(ctx context.Context, req *connect.Request[clipv1.ListByFilterRequest]) (*connect.Response[clipv1.ListByFilterResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByFilter(ctx, shared.FilterFromProto(m.GetFilter()), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, shared.FilterRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&clipv1.ListByFilterResponse{Page: pageToProto(p)}), nil
}

// GetFilterCounts 组合筛选各选项的作品数。
func (a *API) GetFilterCounts(ctx context.Context, _ *connect.Request[clipv1.GetFilterCountsRequest]) (*connect.Response[clipv1.GetFilterCountsResponse], error) {
	c, err := a.svc.GetFilterCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&clipv1.GetFilterCountsResponse{Counts: shared.FilterCountsToProto(c)}), nil
}
