package album

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	albumv1 "github.com/bukahou/geass-v3/gen/media/album/v1"
	"github.com/bukahou/geass-v3/gen/media/album/v1/albumv1connect"
)

// API 是 AlbumService 的 gRPC handler 层 (实现 albumv1connect.AlbumServiceHandler)。
//
// 17 RPC: Album 11 (查询 8 + 统计 3) + Track 6 (查询 4 + 统计 3, 不含 Increment 重叠) → 17。
// 错误处理:
//   - service 返回 nil → connect.CodeNotFound
//   - service 返回 error → connect.CodeInternal
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: API 必须实现完整 AlbumServiceHandler 契约。
var _ albumv1connect.AlbumServiceHandler = (*API)(nil)

// ============ Album: 查询 ============

func (a *API) GetByID(ctx context.Context, req *connect.Request[albumv1.GetByIDRequest]) (*connect.Response[albumv1.GetByIDResponse], error) {
	detail, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(err)
	}
	if detail == nil {
		return nil, notFound("album")
	}
	return connect.NewResponse(&albumv1.GetByIDResponse{Detail: albumDetailToProto(detail)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[albumv1.ListByIDsRequest]) (*connect.Response[albumv1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.ListByIDsResponse{Items: albumsToProto(items)}), nil
}

func (a *API) ListAll(ctx context.Context, req *connect.Request[albumv1.ListAllRequest]) (*connect.Response[albumv1.ListAllResponse], error) {
	page, err := a.svc.ListAll(ctx, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.ListAllResponse{Page: albumPageToProto(page)}), nil
}

func (a *API) ListByCategory(ctx context.Context, req *connect.Request[albumv1.ListByCategoryRequest]) (*connect.Response[albumv1.ListByCategoryResponse], error) {
	page, err := a.svc.ListByCategory(ctx, req.Msg.GetCategory(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.ListByCategoryResponse{Page: albumPageToProto(page)}), nil
}

// ListUsedCategories 取在用分类 (去重), 喂前端筛选下拉 (无入参)。
func (a *API) ListUsedCategories(ctx context.Context, req *connect.Request[albumv1.ListUsedCategoriesRequest]) (*connect.Response[albumv1.ListUsedCategoriesResponse], error) {
	out, err := a.svc.ListUsedCategories(ctx)
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.ListUsedCategoriesResponse{Categories: out}), nil
}

// Query 可组合筛选 (重构统一入口): proto → QueryFilter → service。
func (a *API) Query(ctx context.Context, req *connect.Request[albumv1.QueryRequest]) (*connect.Response[albumv1.QueryResponse], error) {
	m := req.Msg
	f := QueryFilter{
		Category: m.GetCategory(),
		Keyword:  m.GetKeyword(),
	}
	if m.GetOrderBy() != albumv1.OrderField_ORDER_FIELD_UNSPECIFIED {
		f.OrderBy = orderFieldFromProto(m.GetOrderBy())
	}
	page, err := a.svc.Query(ctx, f, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.QueryResponse{Page: albumPageToProto(page)}), nil
}

func (a *API) SearchByArtist(ctx context.Context, req *connect.Request[albumv1.SearchByArtistRequest]) (*connect.Response[albumv1.SearchByArtistResponse], error) {
	page, err := a.svc.SearchByArtist(ctx, req.Msg.GetArtist(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.SearchByArtistResponse{Page: albumPageToProto(page)}), nil
}

func (a *API) SearchByTitle(ctx context.Context, req *connect.Request[albumv1.SearchByTitleRequest]) (*connect.Response[albumv1.SearchByTitleResponse], error) {
	page, err := a.svc.SearchByTitle(ctx, req.Msg.GetTitle(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.SearchByTitleResponse{Page: albumPageToProto(page)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[albumv1.ListByOrderRequest]) (*connect.Response[albumv1.ListByOrderResponse], error) {
	page, err := a.svc.ListByOrder(ctx, orderFieldFromProto(req.Msg.GetOrderBy()), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.ListByOrderResponse{Page: albumPageToProto(page)}), nil
}

func (a *API) RandomAlbums(ctx context.Context, req *connect.Request[albumv1.RandomAlbumsRequest]) (*connect.Response[albumv1.RandomAlbumsResponse], error) {
	items, err := a.svc.RandomAlbums(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.RandomAlbumsResponse{Items: albumsToProto(items)}), nil
}

// ============ Album: 统计 ============

func (a *API) IncrementPlayCount(ctx context.Context, req *connect.Request[albumv1.IncrementPlayCountRequest]) (*connect.Response[albumv1.IncrementPlayCountResponse], error) {
	if err := a.svc.IncrementPlayCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.IncrementPlayCountResponse{}), nil
}

func (a *API) IncrementFavoriteCount(ctx context.Context, req *connect.Request[albumv1.IncrementFavoriteCountRequest]) (*connect.Response[albumv1.IncrementFavoriteCountResponse], error) {
	if err := a.svc.IncrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.IncrementFavoriteCountResponse{}), nil
}

func (a *API) DecrementFavoriteCount(ctx context.Context, req *connect.Request[albumv1.DecrementFavoriteCountRequest]) (*connect.Response[albumv1.DecrementFavoriteCountResponse], error) {
	if err := a.svc.DecrementFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.DecrementFavoriteCountResponse{}), nil
}

// ============ Track: 查询 ============

func (a *API) GetTrackByID(ctx context.Context, req *connect.Request[albumv1.GetTrackByIDRequest]) (*connect.Response[albumv1.GetTrackByIDResponse], error) {
	detail, err := a.svc.GetTrackByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(err)
	}
	if detail == nil {
		return nil, notFound("track")
	}
	return connect.NewResponse(&albumv1.GetTrackByIDResponse{Detail: trackDetailToProto(detail)}), nil
}

func (a *API) ListTracksByAlbumID(ctx context.Context, req *connect.Request[albumv1.ListTracksByAlbumIDRequest]) (*connect.Response[albumv1.ListTracksByAlbumIDResponse], error) {
	tracks, err := a.svc.ListTracksByAlbumID(ctx, req.Msg.GetAlbumId())
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.ListTracksByAlbumIDResponse{Tracks: trackViewsToProto(tracks)}), nil
}

func (a *API) SearchTracksByTitle(ctx context.Context, req *connect.Request[albumv1.SearchTracksByTitleRequest]) (*connect.Response[albumv1.SearchTracksByTitleResponse], error) {
	page, err := a.svc.SearchTracksByTitle(ctx, req.Msg.GetTitle(), int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.SearchTracksByTitleResponse{Page: trackPageToProto(page)}), nil
}

func (a *API) RandomTracks(ctx context.Context, req *connect.Request[albumv1.RandomTracksRequest]) (*connect.Response[albumv1.RandomTracksResponse], error) {
	tracks, err := a.svc.RandomTracks(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.RandomTracksResponse{Tracks: trackViewsToProto(tracks)}), nil
}

// ============ Track: 统计 ============

func (a *API) IncrementTrackPlayCount(ctx context.Context, req *connect.Request[albumv1.IncrementTrackPlayCountRequest]) (*connect.Response[albumv1.IncrementTrackPlayCountResponse], error) {
	if err := a.svc.IncrementTrackPlayCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.IncrementTrackPlayCountResponse{}), nil
}

func (a *API) IncrementTrackFavoriteCount(ctx context.Context, req *connect.Request[albumv1.IncrementTrackFavoriteCountRequest]) (*connect.Response[albumv1.IncrementTrackFavoriteCountResponse], error) {
	if err := a.svc.IncrementTrackFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.IncrementTrackFavoriteCountResponse{}), nil
}

func (a *API) DecrementTrackFavoriteCount(ctx context.Context, req *connect.Request[albumv1.DecrementTrackFavoriteCountRequest]) (*connect.Response[albumv1.DecrementTrackFavoriteCountResponse], error) {
	if err := a.svc.DecrementTrackFavoriteCount(ctx, req.Msg.GetId()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&albumv1.DecrementTrackFavoriteCountResponse{}), nil
}

// ============ 错误辅助 ============

func internalErr(err error) error {
	return connect.NewError(connect.CodeInternal, err)
}

func notFound(resource string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(resource+" 未找到"))
}
