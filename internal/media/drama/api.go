package drama

import (
	"context"

	"connectrpc.com/connect"

	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 DramaService 的 gRPC handler 层 (实现 dramav1connect.DramaServiceHandler)。
//
// 职责: 解 request → 调 service → mapper 转 proto → 包 Response。
// 错误处理统一约定 (跟 anime/api.go 一致):
//   - service 返回 nil (找不到记录)        → connect.CodeNotFound
//   - service 返回 error (DB / 其他失败)   → connect.CodeInternal (包原 err 透出; 请求已取消 / 超时另分, 见 pkg/rpcerror)
type API struct {
	svc Service
}

// NewAPI 工厂构造。由 register.go 用 service 实例注入。
func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: 确保 API 实现了 dramav1connect.DramaServiceHandler 全部方法。
var _ dramav1connect.DramaServiceHandler = (*API)(nil)

// ============ 单条 ============

func (a *API) GetByID(ctx context.Context, req *connect.Request[dramav1.GetByIDRequest]) (*connect.Response[dramav1.GetByIDResponse], error) {
	detail, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, shared.LookupRPCError(ctx, err, "drama", internalErr)
	}
	return connect.NewResponse(&dramav1.GetByIDResponse{Detail: dramaDetailToProto(detail)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[dramav1.ListByIDsRequest]) (*connect.Response[dramav1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListByIDsResponse{Items: dramasToProto(items)}), nil
}

// ============ 分页列表 ============

func (a *API) ListByCountry(ctx context.Context, req *connect.Request[dramav1.ListByCountryRequest]) (*connect.Response[dramav1.ListByCountryResponse], error) {
	page, err := a.svc.ListByCountry(ctx, req.Msg.GetCountry(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListByCountryResponse{Page: pageToProto(page)}), nil
}

// ============ 搜索 & 排序 ============

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[dramav1.SearchByKeywordRequest]) (*connect.Response[dramav1.SearchByKeywordResponse], error) {
	page, err := a.svc.SearchByKeyword(ctx, req.Msg.GetKeyword(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.SearchByKeywordResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[dramav1.ListByOrderRequest]) (*connect.Response[dramav1.ListByOrderResponse], error) {
	page, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListByOrderResponse{Page: pageToProto(page)}), nil
}

// ============ 标签筛选 ============

func (a *API) ListByTags(ctx context.Context, req *connect.Request[dramav1.ListByTagsRequest]) (*connect.Response[dramav1.ListByTagsResponse], error) {
	page, err := a.svc.ListByTags(ctx, req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListByTagsResponse{Page: pageToProto(page)}), nil
}

// ============ 错误辅助 ============

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}

// ListUsedTagCounts 在用标签 + 作品数, 按 count 倒序 —— 片库按标签分段用。
//
// ⚠️ 出参是 tag_id、count 与配图 URL; 名字由网关经 tag 服务解析 (守模块边界)。
func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[dramav1.ListUsedTagCountsRequest]) (*connect.Response[dramav1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*dramav1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &dramav1.TagCount{TagId: r.TagID, Count: int32(r.Count), ImageUrl: r.Image})
	}
	return connect.NewResponse(&dramav1.ListUsedTagCountsResponse{Items: items}), nil
}

// ListFacetStats 维度取值 + 作品数 + 配图 (国家 / 地区)。
func (a *API) ListFacetStats(ctx context.Context, req *connect.Request[dramav1.ListFacetStatsRequest]) (*connect.Response[dramav1.ListFacetStatsResponse], error) {
	m := req.Msg
	order, err := shared.FacetOrderFromProto(m.GetOrder())
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	stats, err := a.svc.ListFacetStats(ctx, shared.DimFromProto(m.GetDim()), m.GetKeyword(), int(m.GetLimit()), order)
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&dramav1.ListFacetStatsResponse{Items: shared.FacetStatsToProto(stats)}), nil
}

// ListReleaseYearCounts 各首播年份的作品数, 年份升序 (首页片库的柱图)。
func (a *API) ListReleaseYearCounts(ctx context.Context, _ *connect.Request[dramav1.ListReleaseYearCountsRequest]) (*connect.Response[dramav1.ListReleaseYearCountsResponse], error) {
	rows, err := a.svc.ListReleaseYearCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*dramav1.YearCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &dramav1.YearCount{Year: int32(r.Year), Count: int32(r.Count)})
	}
	return connect.NewResponse(&dramav1.ListReleaseYearCountsResponse{Items: items}), nil
}

// ============ 组合筛选 ============

// ListByFilter 组合筛选: 条件在本类做不到 → InvalidArgument。
func (a *API) ListByFilter(ctx context.Context, req *connect.Request[dramav1.ListByFilterRequest]) (*connect.Response[dramav1.ListByFilterResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByFilter(ctx, shared.FilterFromProto(m.GetFilter()), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, shared.FilterRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&dramav1.ListByFilterResponse{Page: pageToProto(p)}), nil
}

// GetFilterCounts 组合筛选各选项的作品数。
func (a *API) GetFilterCounts(ctx context.Context, _ *connect.Request[dramav1.GetFilterCountsRequest]) (*connect.Response[dramav1.GetFilterCountsResponse], error) {
	c, err := a.svc.GetFilterCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.GetFilterCountsResponse{Counts: shared.FilterCountsToProto(c)}), nil
}
