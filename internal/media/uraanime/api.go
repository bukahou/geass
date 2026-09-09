package uraanime

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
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
		return nil, internalErr(err)
	}
	if d == nil {
		return nil, notFound("uraanime")
	}
	return connect.NewResponse(&uraanimev1.GetByIDResponse{Detail: uraAnimeDetailToProto(d)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[uraanimev1.ListByIDsRequest]) (*connect.Response[uraanimev1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListByIDsResponse{Items: uraAnimesToProto(items)}), nil
}

// ============ 分页列表 ============

func (a *API) ListAll(ctx context.Context, req *connect.Request[uraanimev1.ListAllRequest]) (*connect.Response[uraanimev1.ListAllResponse], error) {
	p, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListAllResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListBySeries(ctx context.Context, req *connect.Request[uraanimev1.ListBySeriesRequest]) (*connect.Response[uraanimev1.ListBySeriesResponse], error) {
	p, err := a.svc.ListBySeries(ctx, req.Msg.GetSeries(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListBySeriesResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByStudio(ctx context.Context, req *connect.Request[uraanimev1.ListByStudioRequest]) (*connect.Response[uraanimev1.ListByStudioResponse], error) {
	p, err := a.svc.ListByStudio(ctx, req.Msg.GetStudio(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListByStudioResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByYear(ctx context.Context, req *connect.Request[uraanimev1.ListByYearRequest]) (*connect.Response[uraanimev1.ListByYearResponse], error) {
	p, err := a.svc.ListByYear(ctx, req.Msg.GetYear(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListByYearResponse{Page: pageToProto(p)}), nil
}

// ============ 搜索 / 排序 ============

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[uraanimev1.SearchByKeywordRequest]) (*connect.Response[uraanimev1.SearchByKeywordResponse], error) {
	p, err := a.svc.SearchByKeyword(ctx, req.Msg.GetKeyword(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.SearchByKeywordResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[uraanimev1.ListByOrderRequest]) (*connect.Response[uraanimev1.ListByOrderResponse], error) {
	p, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListByOrderResponse{Page: pageToProto(p)}), nil
}

// ============ 标签 ============

func (a *API) ListByTags(ctx context.Context, req *connect.Request[uraanimev1.ListByTagsRequest]) (*connect.Response[uraanimev1.ListByTagsResponse], error) {
	p, err := a.svc.ListByTags(ctx, req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListByTagsResponse{Page: pageToProto(p)}), nil
}

// Query 全维度可组合筛选 (重构统一入口): proto → QueryFilter → service。
func (a *API) Query(ctx context.Context, req *connect.Request[uraanimev1.QueryRequest]) (*connect.Response[uraanimev1.QueryResponse], error) {
	m := req.Msg
	f := QueryFilter{
		TagIDs:  m.GetTagIds(),
		Series:  m.GetSeries(),
		Studio:  m.GetStudio(),
		Year:    m.GetYear(),
		Keyword: m.GetKeyword(),
	}
	if m.GetOrderBy() != uraanimev1.OrderField_ORDER_FIELD_UNSPECIFIED {
		f.OrderBy = orderFieldFromProto(m.GetOrderBy())
	}
	p, err := a.svc.Query(ctx, f, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.QueryResponse{Page: pageToProto(p)}), nil
}

// ============ URL / TagID ============

func (a *API) GetURL(ctx context.Context, req *connect.Request[uraanimev1.GetURLRequest]) (*connect.Response[uraanimev1.GetURLResponse], error) {
	url, err := a.svc.GetURL(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(err)
	}
	if url == "" {
		return nil, notFound("uraanime")
	}
	return connect.NewResponse(&uraanimev1.GetURLResponse{Url: url}), nil
}

func (a *API) GetTagIDs(ctx context.Context, req *connect.Request[uraanimev1.GetTagIDsRequest]) (*connect.Response[uraanimev1.GetTagIDsResponse], error) {
	ids, err := a.svc.GetTagIDs(ctx, req.Msg.GetUraAnimeId())
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.GetTagIDsResponse{TagIds: ids}), nil
}

// ListUsedTagIDs 取 uraanime 在用题材标签 (去重 tag_id), 给题材筛选器用 (无入参)。
func (a *API) ListUsedTagIDs(ctx context.Context, req *connect.Request[uraanimev1.ListUsedTagIDsRequest]) (*connect.Response[uraanimev1.ListUsedTagIDsResponse], error) {
	ids, err := a.svc.ListUsedTagIDs(ctx)
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListUsedTagIDsResponse{TagIds: ids}), nil
}

// ListUsedSeries / Studios / Years: 取主表筛选维度在用值 (去重), 喂前端下拉 (无入参)。

func (a *API) ListUsedSeries(ctx context.Context, req *connect.Request[uraanimev1.ListUsedSeriesRequest]) (*connect.Response[uraanimev1.ListUsedSeriesResponse], error) {
	out, err := a.svc.ListUsedSeries(ctx)
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListUsedSeriesResponse{Series: out}), nil
}

func (a *API) ListUsedStudios(ctx context.Context, req *connect.Request[uraanimev1.ListUsedStudiosRequest]) (*connect.Response[uraanimev1.ListUsedStudiosResponse], error) {
	out, err := a.svc.ListUsedStudios(ctx)
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListUsedStudiosResponse{Studios: out}), nil
}

func (a *API) ListUsedYears(ctx context.Context, req *connect.Request[uraanimev1.ListUsedYearsRequest]) (*connect.Response[uraanimev1.ListUsedYearsResponse], error) {
	out, err := a.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.ListUsedYearsResponse{Years: out}), nil
}

// ============ 统计 ============

func (a *API) IncrementViewCount(ctx context.Context, req *connect.Request[uraanimev1.IncrementViewCountRequest]) (*connect.Response[uraanimev1.IncrementViewCountResponse], error) {
	if err := a.svc.IncrementViewCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.IncrementViewCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[uraanimev1.IncrementFavoriteCountRequest]) (*connect.Response[uraanimev1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[uraanimev1.DecrementFavoriteCountRequest]) (*connect.Response[uraanimev1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&uraanimev1.DecrementFavoriteCountResponse{}), nil
}

// ============ 错误辅助 ============

func internalErr(err error) error {
	return connect.NewError(connect.CodeInternal, err)
}

func notFound(resource string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(resource+" 未找到"))
}

// ListUsedTagCounts 在用标签 + 作品数, 按 count 倒序 —— 片库按标签分段用。
//
// ⚠️ 出参只有 tag_id 与 count; 名字由网关经 tag 服务解析 (守模块边界)。
func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[uraanimev1.ListUsedTagCountsRequest]) (*connect.Response[uraanimev1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(err)
	}
	items := make([]*uraanimev1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &uraanimev1.TagCount{TagId: r.TagID, Count: int32(r.Count)})
	}
	return connect.NewResponse(&uraanimev1.ListUsedTagCountsResponse{Items: items}), nil
}
