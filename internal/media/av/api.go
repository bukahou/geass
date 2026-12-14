package av

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 AVService 的 gRPC handler 层 (实现 avv1connect.AVServiceHandler)。
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: 确保实现了 AVServiceHandler 全部 15 个方法。
var _ avv1connect.AVServiceHandler = (*API)(nil)

// ============ 单条 ============

func (a *API) GetByID(ctx context.Context, req *connect.Request[avv1.GetByIDRequest]) (*connect.Response[avv1.GetByIDResponse], error) {
	d, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if d == nil {
		return nil, notFound("av")
	}
	return connect.NewResponse(&avv1.GetByIDResponse{Detail: avDetailToProto(d)}), nil
}

func (a *API) GetByCode(ctx context.Context, req *connect.Request[avv1.GetByCodeRequest]) (*connect.Response[avv1.GetByCodeResponse], error) {
	d, err := a.svc.GetByCode(ctx, req.Msg.GetCode())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if d == nil {
		return nil, notFound("av")
	}
	return connect.NewResponse(&avv1.GetByCodeResponse{Detail: avDetailToProto(d)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[avv1.ListByIDsRequest]) (*connect.Response[avv1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListByIDsResponse{Items: avsToProto(items)}), nil
}

// ============ 分页列表 ============

func (a *API) ListAll(ctx context.Context, req *connect.Request[avv1.ListAllRequest]) (*connect.Response[avv1.ListAllResponse], error) {
	p, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListAllResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByActress(ctx context.Context, req *connect.Request[avv1.ListByActressRequest]) (*connect.Response[avv1.ListByActressResponse], error) {
	p, err := a.svc.ListByActress(ctx, req.Msg.GetActress(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListByActressResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByMaker(ctx context.Context, req *connect.Request[avv1.ListByMakerRequest]) (*connect.Response[avv1.ListByMakerResponse], error) {
	p, err := a.svc.ListByMaker(ctx, req.Msg.GetMaker(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListByMakerResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByLabel(ctx context.Context, req *connect.Request[avv1.ListByLabelRequest]) (*connect.Response[avv1.ListByLabelResponse], error) {
	p, err := a.svc.ListByLabel(ctx, req.Msg.GetLabel(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListByLabelResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListBySeries(ctx context.Context, req *connect.Request[avv1.ListBySeriesRequest]) (*connect.Response[avv1.ListBySeriesResponse], error) {
	p, err := a.svc.ListBySeries(ctx, req.Msg.GetSeries(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListBySeriesResponse{Page: pageToProto(p)}), nil
}

// ============ 维度统计 ============

func (a *API) ListFacetStats(ctx context.Context, req *connect.Request[avv1.ListFacetStatsRequest]) (*connect.Response[avv1.ListFacetStatsResponse], error) {
	m := req.Msg
	order, err := shared.FacetOrderFromProto(m.GetOrder())
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	stats, err := a.svc.ListFacetStats(ctx, shared.DimFromProto(m.GetDim()), m.GetKeyword(), int(m.GetLimit()), order)
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&avv1.ListFacetStatsResponse{Items: shared.FacetStatsToProto(stats)}), nil
}

func (a *API) GetFacetSummary(ctx context.Context, req *connect.Request[avv1.GetFacetSummaryRequest]) (*connect.Response[avv1.GetFacetSummaryResponse], error) {
	sum, err := a.svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimFromProto(req.Msg.GetDim()), Value: req.Msg.GetValue(), TagIDs: req.Msg.GetTagIds()})
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&avv1.GetFacetSummaryResponse{Summary: shared.FacetSummaryToProto(sum)}), nil
}

func (a *API) ListReleaseYearCounts(ctx context.Context, _ *connect.Request[avv1.ListReleaseYearCountsRequest]) (*connect.Response[avv1.ListReleaseYearCountsResponse], error) {
	items, err := a.svc.ListReleaseYearCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListReleaseYearCountsResponse{Items: shared.YearCountsToProto(items)}), nil
}

func (a *API) ListByYear(ctx context.Context, req *connect.Request[avv1.ListByYearRequest]) (*connect.Response[avv1.ListByYearResponse], error) {
	p, err := a.svc.ListByYear(ctx, req.Msg.GetYear(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListByYearResponse{Page: pageToProto(p)}), nil
}

// ============ 搜索 / 排序 ============

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[avv1.SearchByKeywordRequest]) (*connect.Response[avv1.SearchByKeywordResponse], error) {
	p, err := a.svc.SearchByKeyword(ctx, req.Msg.GetKeyword(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.SearchByKeywordResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[avv1.ListByOrderRequest]) (*connect.Response[avv1.ListByOrderResponse], error) {
	p, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListByOrderResponse{Page: pageToProto(p)}), nil
}

// ============ 标签 ============

func (a *API) ListByTags(ctx context.Context, req *connect.Request[avv1.ListByTagsRequest]) (*connect.Response[avv1.ListByTagsResponse], error) {
	p, err := a.svc.ListByTags(ctx, req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListByTagsResponse{Page: pageToProto(p)}), nil
}

// Query 全维度可组合筛选 (重构统一入口): proto → QueryFilter → service。
func (a *API) Query(ctx context.Context, req *connect.Request[avv1.QueryRequest]) (*connect.Response[avv1.QueryResponse], error) {
	m := req.Msg
	f := QueryFilter{
		TagIDs:  m.GetTagIds(),
		Actress: m.GetActress(),
		Maker:   m.GetMaker(),
		Year:    m.GetYear(),
		Keyword: m.GetKeyword(),
	}
	if m.GetOrderBy() != avv1.OrderField_ORDER_FIELD_UNSPECIFIED {
		f.OrderBy = orderFieldFromProto(m.GetOrderBy())
	}
	p, err := a.svc.Query(ctx, f, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.QueryResponse{Page: pageToProto(p)}), nil
}

// ============ URL / TagID ============

func (a *API) GetURL(ctx context.Context, req *connect.Request[avv1.GetURLRequest]) (*connect.Response[avv1.GetURLResponse], error) {
	url, err := a.svc.GetURL(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if url == "" {
		return nil, notFound("av")
	}
	return connect.NewResponse(&avv1.GetURLResponse{Url: url}), nil
}

// ListUsedTagIDs 取 av 在用题材标签 (去重 tag_id), 给题材筛选器用 (无入参)。
func (a *API) ListUsedTagIDs(ctx context.Context, req *connect.Request[avv1.ListUsedTagIDsRequest]) (*connect.Response[avv1.ListUsedTagIDsResponse], error) {
	ids, err := a.svc.ListUsedTagIDs(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListUsedTagIDsResponse{TagIds: ids}), nil
}

// ListActresses 取 av 演员列表 (去重), 给演员筛选器用 (无入参)。
func (a *API) ListActresses(ctx context.Context, req *connect.Request[avv1.ListActressesRequest]) (*connect.Response[avv1.ListActressesResponse], error) {
	actresses, err := a.svc.ListActresses(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListActressesResponse{Actresses: actresses}), nil
}

// ListActressCounts 主演 + 作品数 (合演已拆分), 给浏览页的主演筛选按钮用。
func (a *API) ListActressCounts(ctx context.Context, req *connect.Request[avv1.ListActressCountsRequest]) (*connect.Response[avv1.ListActressCountsResponse], error) {
	rows, err := a.svc.ListActressCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*avv1.ActressCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &avv1.ActressCount{Name: r.Name, Count: int32(r.Count), ImageUrl: r.ImageURL})
	}
	return connect.NewResponse(&avv1.ListActressCountsResponse{Items: items}), nil
}

// ListUsedMakers / Years: 取主表筛选维度在用值 (去重), 喂前端下拉 (无入参)。

func (a *API) ListUsedMakers(ctx context.Context, req *connect.Request[avv1.ListUsedMakersRequest]) (*connect.Response[avv1.ListUsedMakersResponse], error) {
	out, err := a.svc.ListUsedMakers(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListUsedMakersResponse{Makers: out}), nil
}

func (a *API) ListUsedYears(ctx context.Context, req *connect.Request[avv1.ListUsedYearsRequest]) (*connect.Response[avv1.ListUsedYearsResponse], error) {
	out, err := a.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.ListUsedYearsResponse{Years: out}), nil
}

// ============ 统计 ============

func (a *API) IncrementViewCount(ctx context.Context, req *connect.Request[avv1.IncrementViewCountRequest]) (*connect.Response[avv1.IncrementViewCountResponse], error) {
	if err := a.svc.IncrementViewCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.IncrementViewCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[avv1.IncrementFavoriteCountRequest]) (*connect.Response[avv1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[avv1.DecrementFavoriteCountRequest]) (*connect.Response[avv1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.DecrementFavoriteCountResponse{}), nil
}

// ============ 错误辅助 ============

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
func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[avv1.ListUsedTagCountsRequest]) (*connect.Response[avv1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*avv1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &avv1.TagCount{TagId: r.TagID, Count: int32(r.Count), ImageUrl: r.Image})
	}
	return connect.NewResponse(&avv1.ListUsedTagCountsResponse{Items: items}), nil
}

// ============ 组合筛选 ============

// ListByFilter 组合筛选: 条件在本类做不到 → InvalidArgument。
func (a *API) ListByFilter(ctx context.Context, req *connect.Request[avv1.ListByFilterRequest]) (*connect.Response[avv1.ListByFilterResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByFilter(ctx, shared.FilterFromProto(m.GetFilter()), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, shared.FilterRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&avv1.ListByFilterResponse{Page: pageToProto(p)}), nil
}

// GetFilterCounts 组合筛选各选项的作品数。
func (a *API) GetFilterCounts(ctx context.Context, _ *connect.Request[avv1.GetFilterCountsRequest]) (*connect.Response[avv1.GetFilterCountsResponse], error) {
	c, err := a.svc.GetFilterCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&avv1.GetFilterCountsResponse{Counts: shared.FilterCountsToProto(c)}), nil
}
