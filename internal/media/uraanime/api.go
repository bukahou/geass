package uraanime

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 UraAnimeService 的 gRPC handler 层。
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: 确保实现了 UraAnimeServiceHandler 全部 13 个方法。
var _ uraanimev1connect.UraAnimeServiceHandler = (*API)(nil)

// ============ 单条 ============

func (a *API) GetByID(ctx context.Context, req *connect.Request[uraanimev1.GetByIDRequest]) (*connect.Response[uraanimev1.GetByIDResponse], error) {
	d, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if d == nil {
		return nil, notFound("uraanime")
	}
	return connect.NewResponse(&uraanimev1.GetByIDResponse{Detail: uraAnimeDetailToProto(d)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[uraanimev1.ListByIDsRequest]) (*connect.Response[uraanimev1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListByIDsResponse{Items: uraAnimesToProto(items)}), nil
}

// ============ 分页列表 ============

func (a *API) ListAll(ctx context.Context, req *connect.Request[uraanimev1.ListAllRequest]) (*connect.Response[uraanimev1.ListAllResponse], error) {
	p, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListAllResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListBySeries(ctx context.Context, req *connect.Request[uraanimev1.ListBySeriesRequest]) (*connect.Response[uraanimev1.ListBySeriesResponse], error) {
	p, err := a.svc.ListBySeries(ctx, req.Msg.GetSeries(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListBySeriesResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByMaker(ctx context.Context, req *connect.Request[uraanimev1.ListByMakerRequest]) (*connect.Response[uraanimev1.ListByMakerResponse], error) {
	p, err := a.svc.ListByMaker(ctx, req.Msg.GetMaker(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListByMakerResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByLabel(ctx context.Context, req *connect.Request[uraanimev1.ListByLabelRequest]) (*connect.Response[uraanimev1.ListByLabelResponse], error) {
	p, err := a.svc.ListByLabel(ctx, req.Msg.GetLabel(), req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListByLabelResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByYear(ctx context.Context, req *connect.Request[uraanimev1.ListByYearRequest]) (*connect.Response[uraanimev1.ListByYearResponse], error) {
	p, err := a.svc.ListByYear(ctx, req.Msg.GetYear(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListByYearResponse{Page: pageToProto(p)}), nil
}

// ============ 搜索 / 排序 ============

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[uraanimev1.SearchByKeywordRequest]) (*connect.Response[uraanimev1.SearchByKeywordResponse], error) {
	p, err := a.svc.SearchByKeyword(ctx, req.Msg.GetKeyword(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.SearchByKeywordResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[uraanimev1.ListByOrderRequest]) (*connect.Response[uraanimev1.ListByOrderResponse], error) {
	p, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListByOrderResponse{Page: pageToProto(p)}), nil
}

// ============ 标签 ============

func (a *API) ListByTags(ctx context.Context, req *connect.Request[uraanimev1.ListByTagsRequest]) (*connect.Response[uraanimev1.ListByTagsResponse], error) {
	p, err := a.svc.ListByTags(ctx, req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListByTagsResponse{Page: pageToProto(p)}), nil
}

// Query 全维度可组合筛选 (重构统一入口): proto → QueryFilter → service。
func (a *API) Query(ctx context.Context, req *connect.Request[uraanimev1.QueryRequest]) (*connect.Response[uraanimev1.QueryResponse], error) {
	m := req.Msg
	f := QueryFilter{
		TagIDs:  m.GetTagIds(),
		Series:  m.GetSeries(),
		Maker:   m.GetMaker(),
		Year:    m.GetYear(),
		Keyword: m.GetKeyword(),
	}
	if m.GetOrderBy() != uraanimev1.OrderField_ORDER_FIELD_UNSPECIFIED {
		f.OrderBy = orderFieldFromProto(m.GetOrderBy())
	}
	p, err := a.svc.Query(ctx, f, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.QueryResponse{Page: pageToProto(p)}), nil
}

// ============ URL / TagID ============

func (a *API) GetURL(ctx context.Context, req *connect.Request[uraanimev1.GetURLRequest]) (*connect.Response[uraanimev1.GetURLResponse], error) {
	url, err := a.svc.GetURL(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if url == "" {
		return nil, notFound("uraanime")
	}
	return connect.NewResponse(&uraanimev1.GetURLResponse{Url: url}), nil
}

// ListUsedTagIDs 取 uraanime 在用题材标签 (去重 tag_id), 给题材筛选器用 (无入参)。
func (a *API) ListUsedTagIDs(ctx context.Context, req *connect.Request[uraanimev1.ListUsedTagIDsRequest]) (*connect.Response[uraanimev1.ListUsedTagIDsResponse], error) {
	ids, err := a.svc.ListUsedTagIDs(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListUsedTagIDsResponse{TagIds: ids}), nil
}

// ListUsedSeries / Makers / Years: 取主表筛选维度在用值 (去重), 喂前端下拉 (无入参)。

func (a *API) ListUsedSeries(ctx context.Context, req *connect.Request[uraanimev1.ListUsedSeriesRequest]) (*connect.Response[uraanimev1.ListUsedSeriesResponse], error) {
	out, err := a.svc.ListUsedSeries(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListUsedSeriesResponse{Series: out}), nil
}

func (a *API) ListUsedMakers(ctx context.Context, req *connect.Request[uraanimev1.ListUsedMakersRequest]) (*connect.Response[uraanimev1.ListUsedMakersResponse], error) {
	out, err := a.svc.ListUsedMakers(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListUsedMakersResponse{Makers: out}), nil
}

func (a *API) ListUsedYears(ctx context.Context, req *connect.Request[uraanimev1.ListUsedYearsRequest]) (*connect.Response[uraanimev1.ListUsedYearsResponse], error) {
	out, err := a.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListUsedYearsResponse{Years: out}), nil
}

// ============ 统计 ============

func (a *API) IncrementViewCount(ctx context.Context, req *connect.Request[uraanimev1.IncrementViewCountRequest]) (*connect.Response[uraanimev1.IncrementViewCountResponse], error) {
	if err := a.svc.IncrementViewCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.IncrementViewCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[uraanimev1.IncrementFavoriteCountRequest]) (*connect.Response[uraanimev1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[uraanimev1.DecrementFavoriteCountRequest]) (*connect.Response[uraanimev1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.DecrementFavoriteCountResponse{}), nil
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
func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[uraanimev1.ListUsedTagCountsRequest]) (*connect.Response[uraanimev1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*uraanimev1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &uraanimev1.TagCount{TagId: r.TagID, Count: int32(r.Count), ImageUrl: r.Image})
	}
	return connect.NewResponse(&uraanimev1.ListUsedTagCountsResponse{Items: items}), nil
}

// ============ 维度统计 ============

func (a *API) ListFacetStats(ctx context.Context, req *connect.Request[uraanimev1.ListFacetStatsRequest]) (*connect.Response[uraanimev1.ListFacetStatsResponse], error) {
	m := req.Msg
	order, err := shared.FacetOrderFromProto(m.GetOrder())
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	stats, err := a.svc.ListFacetStats(ctx, shared.DimFromProto(m.GetDim()), m.GetKeyword(), int(m.GetLimit()), order)
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&uraanimev1.ListFacetStatsResponse{Items: shared.FacetStatsToProto(stats)}), nil
}

func (a *API) GetFacetSummary(ctx context.Context, req *connect.Request[uraanimev1.GetFacetSummaryRequest]) (*connect.Response[uraanimev1.GetFacetSummaryResponse], error) {
	sum, err := a.svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimFromProto(req.Msg.GetDim()), Value: req.Msg.GetValue(), TagIDs: req.Msg.GetTagIds()})
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&uraanimev1.GetFacetSummaryResponse{Summary: shared.FacetSummaryToProto(sum)}), nil
}

func (a *API) ListReleaseYearCounts(ctx context.Context, _ *connect.Request[uraanimev1.ListReleaseYearCountsRequest]) (*connect.Response[uraanimev1.ListReleaseYearCountsResponse], error) {
	items, err := a.svc.ListReleaseYearCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.ListReleaseYearCountsResponse{Items: shared.YearCountsToProto(items)}), nil
}

// ============ 组合筛选 ============

// ListByFilter 组合筛选: 条件在本类做不到 → InvalidArgument。
func (a *API) ListByFilter(ctx context.Context, req *connect.Request[uraanimev1.ListByFilterRequest]) (*connect.Response[uraanimev1.ListByFilterResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByFilter(ctx, shared.FilterFromProto(m.GetFilter()), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, shared.FilterRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&uraanimev1.ListByFilterResponse{Page: pageToProto(p)}), nil
}

// ListSeriesByFilter 组合筛选按系列合并: 条件在本类做不到 → InvalidArgument (同 ListByFilter)。
func (a *API) ListSeriesByFilter(ctx context.Context, req *connect.Request[uraanimev1.ListSeriesByFilterRequest]) (*connect.Response[uraanimev1.ListSeriesByFilterResponse], error) {
	m := req.Msg
	p, err := a.svc.ListSeriesByFilter(ctx, shared.FilterFromProto(m.GetFilter()), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, shared.FilterRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(seriesPageToProto(p)), nil
}

// GetFilterCounts 组合筛选各选项的作品数。
func (a *API) GetFilterCounts(ctx context.Context, _ *connect.Request[uraanimev1.GetFilterCountsRequest]) (*connect.Response[uraanimev1.GetFilterCountsResponse], error) {
	c, err := a.svc.GetFilterCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&uraanimev1.GetFilterCountsResponse{Counts: shared.FilterCountsToProto(c)}), nil
}
