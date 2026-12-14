package drama

import (
	"context"
	"errors"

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
		return nil, internalErr(ctx, err)
	}
	if detail == nil {
		return nil, notFound("drama")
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

func (a *API) ListAll(ctx context.Context, req *connect.Request[dramav1.ListAllRequest]) (*connect.Response[dramav1.ListAllResponse], error) {
	page, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListAllResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListByType(ctx context.Context, req *connect.Request[dramav1.ListByTypeRequest]) (*connect.Response[dramav1.ListByTypeResponse], error) {
	page, err := a.svc.ListByType(ctx, req.Msg.GetDramaType(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListByTypeResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListByCountry(ctx context.Context, req *connect.Request[dramav1.ListByCountryRequest]) (*connect.Response[dramav1.ListByCountryResponse], error) {
	page, err := a.svc.ListByCountry(ctx, req.Msg.GetCountry(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListByCountryResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListByYear(ctx context.Context, req *connect.Request[dramav1.ListByYearRequest]) (*connect.Response[dramav1.ListByYearResponse], error) {
	page, err := a.svc.ListByYear(ctx, req.Msg.GetYear(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListByYearResponse{Page: pageToProto(page)}), nil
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

// Query 全维度可组合筛选 (重构统一入口): proto → QueryFilter → service。
func (a *API) Query(ctx context.Context, req *connect.Request[dramav1.QueryRequest]) (*connect.Response[dramav1.QueryResponse], error) {
	m := req.Msg
	f := QueryFilter{
		TagIDs:  m.GetTagIds(),
		Type:    m.GetType(),
		Country: m.GetCountry(),
		Year:    m.GetYear(),
		Keyword: m.GetKeyword(),
	}
	if m.GetOrderBy() != dramav1.OrderField_ORDER_FIELD_UNSPECIFIED {
		f.OrderBy = orderFieldFromProto(m.GetOrderBy())
	}
	page, err := a.svc.Query(ctx, f, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.QueryResponse{Page: pageToProto(page)}), nil
}

// ============ 集数 URL (动态生成, 无子表) ============

func (a *API) ListEpisodeURLs(ctx context.Context, req *connect.Request[dramav1.ListEpisodeURLsRequest]) (*connect.Response[dramav1.ListEpisodeURLsResponse], error) {
	urls, err := a.svc.ListEpisodeURLs(ctx, req.Msg.GetDramaId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if urls == nil {
		return nil, notFound("drama")
	}
	return connect.NewResponse(&dramav1.ListEpisodeURLsResponse{Episodes: episodeViewsToProto(urls)}), nil
}

func (a *API) GetEpisodeURL(ctx context.Context, req *connect.Request[dramav1.GetEpisodeURLRequest]) (*connect.Response[dramav1.GetEpisodeURLResponse], error) {
	url, err := a.svc.GetEpisodeURL(ctx, req.Msg.GetDramaId(), req.Msg.GetEpisodeNum())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if url == nil {
		return nil, notFound("episode")
	}
	return connect.NewResponse(&dramav1.GetEpisodeURLResponse{Episode: episodeViewToProto(url)}), nil
}

// ListUsedTagIDs 取 drama 在用题材标签 (去重 tag_id), 给题材筛选器用 (无入参)。
func (a *API) ListUsedTagIDs(ctx context.Context, req *connect.Request[dramav1.ListUsedTagIDsRequest]) (*connect.Response[dramav1.ListUsedTagIDsResponse], error) {
	ids, err := a.svc.ListUsedTagIDs(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListUsedTagIDsResponse{TagIds: ids}), nil
}

// ListUsedCountries 取 drama 在用地区 (去重 country code), 给地区筛选器用 (无入参)。
func (a *API) ListUsedCountries(ctx context.Context, req *connect.Request[dramav1.ListUsedCountriesRequest]) (*connect.Response[dramav1.ListUsedCountriesResponse], error) {
	countries, err := a.svc.ListUsedCountries(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListUsedCountriesResponse{Countries: countries}), nil
}

// ListUsedYears: 取主表筛选维度在用值 (去重), 喂前端下拉 (无入参)。

func (a *API) ListUsedYears(ctx context.Context, req *connect.Request[dramav1.ListUsedYearsRequest]) (*connect.Response[dramav1.ListUsedYearsResponse], error) {
	out, err := a.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.ListUsedYearsResponse{Years: out}), nil
}

// ============ 统计变更 ============

func (a *API) IncrementViewCount(ctx context.Context, req *connect.Request[dramav1.IncrementViewCountRequest]) (*connect.Response[dramav1.IncrementViewCountResponse], error) {
	if err := a.svc.IncrementViewCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.IncrementViewCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[dramav1.IncrementFavoriteCountRequest]) (*connect.Response[dramav1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[dramav1.DecrementFavoriteCountRequest]) (*connect.Response[dramav1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&dramav1.DecrementFavoriteCountResponse{}), nil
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
