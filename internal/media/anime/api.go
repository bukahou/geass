package anime

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 AnimeService 的 gRPC handler 层 (实现 animev1connect.AnimeServiceHandler)。
//
// 职责: 解 request → 调 service → mapper 转 proto → 包 Response。
// 错误处理统一约定:
//   - service 返回 nil (找不到记录)        → connect.CodeNotFound
//   - service 返回 error (DB / 其他失败)   → connect.CodeInternal (包原 err 透出; 请求已取消 / 超时另分, 见 pkg/rpcerror)
type API struct {
	svc Service
}

// NewAPI 工厂构造。由 cmd/media/main.go 用 service 实例注入。
func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: 确保 API 实现了 animev1connect.AnimeServiceHandler 全部方法。
// 如果将来 proto 加 RPC 但忘了实现, 这里会编译报错。
var _ animev1connect.AnimeServiceHandler = (*API)(nil)

// ============ 单条 ============

func (a *API) GetByID(ctx context.Context, req *connect.Request[animev1.GetByIDRequest]) (*connect.Response[animev1.GetByIDResponse], error) {
	detail, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if detail == nil {
		return nil, notFound("anime")
	}
	return connect.NewResponse(&animev1.GetByIDResponse{Detail: animeDetailToProto(detail)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[animev1.ListByIDsRequest]) (*connect.Response[animev1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListByIDsResponse{Items: animesToProto(items)}), nil
}

// ============ 分页列表 ============

func (a *API) ListAll(ctx context.Context, req *connect.Request[animev1.ListAllRequest]) (*connect.Response[animev1.ListAllResponse], error) {
	page, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListAllResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListByType(ctx context.Context, req *connect.Request[animev1.ListByTypeRequest]) (*connect.Response[animev1.ListByTypeResponse], error) {
	page, err := a.svc.ListByType(ctx, req.Msg.GetAnimeType(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListByTypeResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListByStudio(ctx context.Context, req *connect.Request[animev1.ListByStudioRequest]) (*connect.Response[animev1.ListByStudioResponse], error) {
	page, err := a.svc.ListByStudio(ctx, req.Msg.GetStudio(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListByStudioResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListBySeason(ctx context.Context, req *connect.Request[animev1.ListBySeasonRequest]) (*connect.Response[animev1.ListBySeasonResponse], error) {
	page, err := a.svc.ListBySeason(ctx, req.Msg.GetSeason(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListBySeasonResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListByYear(ctx context.Context, req *connect.Request[animev1.ListByYearRequest]) (*connect.Response[animev1.ListByYearResponse], error) {
	page, err := a.svc.ListByYear(ctx, req.Msg.GetYear(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListByYearResponse{Page: pageToProto(page)}), nil
}

// ============ 搜索 & 排序 ============

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[animev1.SearchByKeywordRequest]) (*connect.Response[animev1.SearchByKeywordResponse], error) {
	page, err := a.svc.SearchByKeyword(ctx, req.Msg.GetKeyword(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.SearchByKeywordResponse{Page: pageToProto(page)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[animev1.ListByOrderRequest]) (*connect.Response[animev1.ListByOrderResponse], error) {
	page, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListByOrderResponse{Page: pageToProto(page)}), nil
}

// ============ 标签筛选 ============

func (a *API) ListByTags(ctx context.Context, req *connect.Request[animev1.ListByTagsRequest]) (*connect.Response[animev1.ListByTagsResponse], error) {
	page, err := a.svc.ListByTags(ctx, req.Msg.GetTagIds(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListByTagsResponse{Page: pageToProto(page)}), nil
}

// Query 全维度可组合筛选 (重构统一入口): proto → QueryFilter → service。
func (a *API) Query(ctx context.Context, req *connect.Request[animev1.QueryRequest]) (*connect.Response[animev1.QueryResponse], error) {
	m := req.Msg
	f := QueryFilter{
		TagIDs:  m.GetTagIds(),
		Type:    m.GetType(),
		Studio:  m.GetStudio(),
		Season:  m.GetSeason(),
		Year:    m.GetYear(),
		Keyword: m.GetKeyword(),
		// optional: 没设时是 nil (不加条件), ⛔ 不用 GetIsCompleted (没设也返回 false)
		IsCompleted: m.IsCompleted,
	}
	// order_by 仅在显式指定时设置 (UNSPECIFIED → 空 → repo 用默认 release_date)。
	if m.GetOrderBy() != animev1.OrderField_ORDER_FIELD_UNSPECIFIED {
		f.OrderBy = orderFieldFromProto(m.GetOrderBy())
	}
	page, err := a.svc.Query(ctx, f, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.QueryResponse{Page: pageToProto(page)}), nil
}

// ListUsedTagIDs 取所有 anime 在用的 tag_id (去重), 给"在用标签"筛选器用 (无入参)。
func (a *API) ListUsedTagIDs(ctx context.Context, req *connect.Request[animev1.ListUsedTagIDsRequest]) (*connect.Response[animev1.ListUsedTagIDsResponse], error) {
	ids, err := a.svc.ListUsedTagIDs(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListUsedTagIDsResponse{TagIds: ids}), nil
}

// ListUsedSeasons / Years: 取主表筛选维度在用值 (去重), 喂前端下拉 (无入参)。

func (a *API) ListUsedSeasons(ctx context.Context, req *connect.Request[animev1.ListUsedSeasonsRequest]) (*connect.Response[animev1.ListUsedSeasonsResponse], error) {
	out, err := a.svc.ListUsedSeasons(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*animev1.SeasonCount, 0, len(out))
	for _, s := range out {
		items = append(items, &animev1.SeasonCount{Season: s.Season, Count: s.Count})
	}
	return connect.NewResponse(&animev1.ListUsedSeasonsResponse{Items: items}), nil
}

func (a *API) ListUsedYears(ctx context.Context, req *connect.Request[animev1.ListUsedYearsRequest]) (*connect.Response[animev1.ListUsedYearsResponse], error) {
	out, err := a.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.ListUsedYearsResponse{Years: out}), nil
}

// ============ 子表查询 ============

// ============ 统计变更 ============

func (a *API) IncrementViewCount(ctx context.Context, req *connect.Request[animev1.IncrementViewCountRequest]) (*connect.Response[animev1.IncrementViewCountResponse], error) {
	if err := a.svc.IncrementViewCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.IncrementViewCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[animev1.IncrementFavoriteCountRequest]) (*connect.Response[animev1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[animev1.DecrementFavoriteCountRequest]) (*connect.Response[animev1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.DecrementFavoriteCountResponse{}), nil
}

// ============ 错误辅助 ============

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}

// notFound 返回 CodeNotFound, resource 描述哪种资源没找到 ("anime" / "episode" 等)。
func notFound(resource string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(resource+" 未找到"))
}

// ListUsedTagCounts 在用标签 + 作品数, 按 count 倒序 —— 片库按标签分段用。
//
// ⚠️ 出参是 tag_id、count 与配图 URL; 名字由网关经 tag 服务解析 (守模块边界)。
func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[animev1.ListUsedTagCountsRequest]) (*connect.Response[animev1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*animev1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &animev1.TagCount{TagId: r.TagID, Count: int32(r.Count), ImageUrl: r.Image})
	}
	return connect.NewResponse(&animev1.ListUsedTagCountsResponse{Items: items}), nil
}

// ListReleaseYearCounts 各发行年份的作品数, 年份升序 (首页片库的柱图)。
func (a *API) ListReleaseYearCounts(ctx context.Context, _ *connect.Request[animev1.ListReleaseYearCountsRequest]) (*connect.Response[animev1.ListReleaseYearCountsResponse], error) {
	rows, err := a.svc.ListReleaseYearCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*animev1.YearCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &animev1.YearCount{Year: int32(r.Year), Count: int32(r.Count)})
	}
	return connect.NewResponse(&animev1.ListReleaseYearCountsResponse{Items: items}), nil
}

// ListTopStudios 作品最多的几个工作室 (带配图)。
func (a *API) ListTopStudios(ctx context.Context, req *connect.Request[animev1.ListTopStudiosRequest]) (*connect.Response[animev1.ListTopStudiosResponse], error) {
	order, err := shared.FacetOrderFromProto(req.Msg.GetOrder())
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	rows, err := a.svc.ListTopStudios(ctx, int(req.Msg.GetLimit()), order)
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	items := make([]*animev1.StudioCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &animev1.StudioCount{Studio: r.Studio, Count: int32(r.Count), ImageUrl: r.Image, LatestAt: shared.OptTimestamp(r.Latest)})
	}
	return connect.NewResponse(&animev1.ListTopStudiosResponse{Items: items}), nil
}

// ============ 组合筛选 ============

// ListByFilter 组合筛选: 条件在本类做不到 → InvalidArgument。
func (a *API) ListByFilter(ctx context.Context, req *connect.Request[animev1.ListByFilterRequest]) (*connect.Response[animev1.ListByFilterResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByFilter(ctx, shared.FilterFromProto(m.GetFilter()), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, shared.FilterRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&animev1.ListByFilterResponse{Page: pageToProto(p)}), nil
}

// GetFilterCounts 组合筛选各选项的作品数。
func (a *API) GetFilterCounts(ctx context.Context, _ *connect.Request[animev1.GetFilterCountsRequest]) (*connect.Response[animev1.GetFilterCountsResponse], error) {
	c, err := a.svc.GetFilterCounts(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&animev1.GetFilterCountsResponse{Counts: shared.FilterCountsToProto(c)}), nil
}
