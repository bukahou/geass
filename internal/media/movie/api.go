package movie

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 MovieService 的 gRPC handler 层 (瘦转发: 解包 → 调 service → 包响应)。
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: 确保实现了 MovieServiceHandler 全部方法。
var _ moviev1connect.MovieServiceHandler = (*API)(nil)

// ============ 单条 / 批量 ============

func (a *API) GetByID(ctx context.Context, req *connect.Request[moviev1.GetByIDRequest]) (*connect.Response[moviev1.GetByIDResponse], error) {
	d, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if d == nil {
		return nil, notFound("电影")
	}
	return connect.NewResponse(&moviev1.GetByIDResponse{Detail: movieDetailToProto(d)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[moviev1.ListByIDsRequest]) (*connect.Response[moviev1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListByIDsResponse{Items: moviesToProto(items)}), nil
}

// ============ 分页列表 ============

func (a *API) ListAll(ctx context.Context, req *connect.Request[moviev1.ListAllRequest]) (*connect.Response[moviev1.ListAllResponse], error) {
	p, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListAllResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[moviev1.ListByOrderRequest]) (*connect.Response[moviev1.ListByOrderResponse], error) {
	p, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListByOrderResponse{Page: pageToProto(p)}), nil
}

// ============ 搜索 ============

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[moviev1.SearchByKeywordRequest]) (*connect.Response[moviev1.SearchByKeywordResponse], error) {
	p, err := a.svc.SearchByKeyword(ctx, req.Msg.GetKeyword(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.SearchByKeywordResponse{Page: pageToProto(p)}), nil
}

// ============ 标签筛选 ============

func (a *API) ListByTags(ctx context.Context, req *connect.Request[moviev1.ListByTagsRequest]) (*connect.Response[moviev1.ListByTagsResponse], error) {
	p, err := a.svc.ListByTags(ctx, req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListByTagsResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedTagIDs(ctx context.Context, req *connect.Request[moviev1.ListUsedTagIDsRequest]) (*connect.Response[moviev1.ListUsedTagIDsResponse], error) {
	ids, err := a.svc.ListUsedTagIDs(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListUsedTagIDsResponse{TagIds: ids}), nil
}

// ============ 主创筛选 (导演 / 主演) ============

func (a *API) ListByDirector(ctx context.Context, req *connect.Request[moviev1.ListByDirectorRequest]) (*connect.Response[moviev1.ListByDirectorResponse], error) {
	p, err := a.svc.ListByDirector(ctx, req.Msg.GetDirector(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListByDirectorResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedDirectors(ctx context.Context, req *connect.Request[moviev1.ListUsedDirectorsRequest]) (*connect.Response[moviev1.ListUsedDirectorsResponse], error) {
	directors, err := a.svc.ListUsedDirectors(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListUsedDirectorsResponse{Directors: directors}), nil
}

func (a *API) ListByActor(ctx context.Context, req *connect.Request[moviev1.ListByActorRequest]) (*connect.Response[moviev1.ListByActorResponse], error) {
	p, err := a.svc.ListByActor(ctx, req.Msg.GetActor(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListByActorResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedActors(ctx context.Context, req *connect.Request[moviev1.ListUsedActorsRequest]) (*connect.Response[moviev1.ListUsedActorsResponse], error) {
	actors, err := a.svc.ListUsedActors(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListUsedActorsResponse{Actors: actors}), nil
}

// ============ 地区 / 年份筛选 ============

func (a *API) ListByCountry(ctx context.Context, req *connect.Request[moviev1.ListByCountryRequest]) (*connect.Response[moviev1.ListByCountryResponse], error) {
	p, err := a.svc.ListByCountry(ctx, req.Msg.GetCountry(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListByCountryResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedCountries(ctx context.Context, req *connect.Request[moviev1.ListUsedCountriesRequest]) (*connect.Response[moviev1.ListUsedCountriesResponse], error) {
	countries, err := a.svc.ListUsedCountries(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListUsedCountriesResponse{Countries: countries}), nil
}

func (a *API) ListByYear(ctx context.Context, req *connect.Request[moviev1.ListByYearRequest]) (*connect.Response[moviev1.ListByYearResponse], error) {
	p, err := a.svc.ListByYear(ctx, req.Msg.GetYear(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListByYearResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedYears(ctx context.Context, req *connect.Request[moviev1.ListUsedYearsRequest]) (*connect.Response[moviev1.ListUsedYearsResponse], error) {
	years, err := a.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.ListUsedYearsResponse{Years: years}), nil
}

// ============ Tag ID ============

// ============ 统计变更 ============

func (a *API) IncrementViewCount(ctx context.Context, req *connect.Request[moviev1.IncrementViewCountRequest]) (*connect.Response[moviev1.IncrementViewCountResponse], error) {
	if err := a.svc.IncrementViewCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.IncrementViewCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[moviev1.IncrementFavoriteCountRequest]) (*connect.Response[moviev1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[moviev1.DecrementFavoriteCountRequest]) (*connect.Response[moviev1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.DecrementFavoriteCountResponse{}), nil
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
// ⚠️ 出参是 tag_id、count 与配图 URL; 名字由网关经 tag 服务解析 (守模块边界)。
func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[moviev1.ListUsedTagCountsRequest]) (*connect.Response[moviev1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*moviev1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &moviev1.TagCount{TagId: r.TagID, Count: int32(r.Count), ImageUrl: r.Image})
	}
	return connect.NewResponse(&moviev1.ListUsedTagCountsResponse{Items: items}), nil
}

// ListReleaseYearCounts 各上映年份的作品数, 年份升序 (首页片库的柱图)。
func (a *API) ListReleaseYearCounts(ctx context.Context, _ *connect.Request[moviev1.ListReleaseYearCountsRequest]) (*connect.Response[moviev1.ListReleaseYearCountsResponse], error) {
	rows, err := a.svc.ListReleaseYearCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*moviev1.YearCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &moviev1.YearCount{Year: int32(r.Year), Count: int32(r.Count)})
	}
	return connect.NewResponse(&moviev1.ListReleaseYearCountsResponse{Items: items}), nil
}

// ListFacetStats 维度取值 + 作品数 + 配图 (导演 / 演员 / 国家)。
func (a *API) ListFacetStats(ctx context.Context, req *connect.Request[moviev1.ListFacetStatsRequest]) (*connect.Response[moviev1.ListFacetStatsResponse], error) {
	m := req.Msg
	order, err := shared.FacetOrderFromProto(m.GetOrder())
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	stats, err := a.svc.ListFacetStats(ctx, shared.DimFromProto(m.GetDim()), m.GetKeyword(), int(m.GetLimit()), order)
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&moviev1.ListFacetStatsResponse{Items: shared.FacetStatsToProto(stats)}), nil
}

// ============ 组合筛选 ============

// ListByFilter 组合筛选: 条件在本类做不到 → InvalidArgument。
func (a *API) ListByFilter(ctx context.Context, req *connect.Request[moviev1.ListByFilterRequest]) (*connect.Response[moviev1.ListByFilterResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByFilter(ctx, shared.FilterFromProto(m.GetFilter()), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, shared.FilterRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&moviev1.ListByFilterResponse{Page: pageToProto(p)}), nil
}

// GetFilterCounts 组合筛选各选项的作品数。
func (a *API) GetFilterCounts(ctx context.Context, _ *connect.Request[moviev1.GetFilterCountsRequest]) (*connect.Response[moviev1.GetFilterCountsResponse], error) {
	c, err := a.svc.GetFilterCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&moviev1.GetFilterCountsResponse{Counts: shared.FilterCountsToProto(c)}), nil
}
