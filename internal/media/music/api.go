package music

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	"github.com/bukahou/geass/gen/media/music/v1/musicv1connect"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 MusicService 的 handler 层。
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

var _ musicv1connect.MusicServiceHandler = (*API)(nil)

// ============ 专辑 ============

func (a *API) GetAlbum(ctx context.Context, req *connect.Request[musicv1.GetAlbumRequest]) (*connect.Response[musicv1.GetAlbumResponse], error) {
	album, songs, err := a.svc.GetAlbum(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if album == nil {
		return nil, notFound("专辑")
	}
	return connect.NewResponse(&musicv1.GetAlbumResponse{
		Album: albumToProto(album),
		Songs: songsToProto(songs),
	}), nil
}

func (a *API) ListAlbumsByIDs(ctx context.Context, req *connect.Request[musicv1.ListAlbumsByIDsRequest]) (*connect.Response[musicv1.ListAlbumsByIDsResponse], error) {
	items, err := a.svc.ListAlbumsByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.ListAlbumsByIDsResponse{Items: albumsToProto(items)}), nil
}

func (a *API) ListAlbumsByOrder(ctx context.Context, req *connect.Request[musicv1.ListAlbumsByOrderRequest]) (*connect.Response[musicv1.ListAlbumsByOrderResponse], error) {
	group, err := albumGroupFromProto(req.Msg.GetGroup())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	p, err := a.svc.ListAlbumsByOrder(ctx, group, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.ListAlbumsByOrderResponse{Page: albumPageToProto(p)}), nil
}

func (a *API) ListAlbumsByArtist(ctx context.Context, req *connect.Request[musicv1.ListAlbumsByArtistRequest]) (*connect.Response[musicv1.ListAlbumsByArtistResponse], error) {
	m := req.Msg
	group, err := albumGroupFromProto(m.GetGroup())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	p, err := a.svc.ListAlbumsByArtist(ctx, m.GetArtist(), group, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.ListAlbumsByArtistResponse{Page: albumPageToProto(p)}), nil
}

func (a *API) ListAlbumsByCategory(ctx context.Context, req *connect.Request[musicv1.ListAlbumsByCategoryRequest]) (*connect.Response[musicv1.ListAlbumsByCategoryResponse], error) {
	m := req.Msg
	p, err := a.svc.ListAlbumsByCategory(ctx, m.GetCategory(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.ListAlbumsByCategoryResponse{Page: albumPageToProto(p)}), nil
}

func (a *API) SearchAlbums(ctx context.Context, req *connect.Request[musicv1.SearchAlbumsRequest]) (*connect.Response[musicv1.SearchAlbumsResponse], error) {
	m := req.Msg
	p, err := a.svc.SearchAlbums(ctx, m.GetKeyword(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.SearchAlbumsResponse{Page: albumPageToProto(p)}), nil
}

func (a *API) RandomAlbums(ctx context.Context, req *connect.Request[musicv1.RandomAlbumsRequest]) (*connect.Response[musicv1.RandomAlbumsResponse], error) {
	m := req.Msg
	items, err := a.svc.RandomAlbums(ctx, m.GetCategory(), int(m.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.RandomAlbumsResponse{Items: albumsToProto(items)}), nil
}

// ============ 歌手 ============

func (a *API) ListArtists(ctx context.Context, req *connect.Request[musicv1.ListArtistsRequest]) (*connect.Response[musicv1.ListArtistsResponse], error) {
	items, err := a.svc.ListArtists(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	out := make([]*musicv1.ArtistSummary, 0, len(items))
	for _, v := range items {
		out = append(out, &musicv1.ArtistSummary{
			Id: v.ID, Name: v.Name, AlbumCount: int32(v.AlbumCount), CoverUrl: v.CoverURL,
			SongCount: int32(v.SongCount), FirstYear: int32(v.FirstYear), LastYear: int32(v.LastYear),
			Country: v.Country,
		})
	}
	return connect.NewResponse(&musicv1.ListArtistsResponse{Items: out}), nil
}

// ============ 歌曲 ============

func (a *API) GetSong(ctx context.Context, req *connect.Request[musicv1.GetSongRequest]) (*connect.Response[musicv1.GetSongResponse], error) {
	s, err := a.svc.GetSong(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if s == nil {
		return nil, notFound("歌曲")
	}
	return connect.NewResponse(&musicv1.GetSongResponse{Song: songToProto(s)}), nil
}

func (a *API) ListSongs(ctx context.Context, req *connect.Request[musicv1.ListSongsRequest]) (*connect.Response[musicv1.ListSongsResponse], error) {
	m := req.Msg
	list := a.svc.ListSongs
	if m.GetOrder() == musicv1.SongOrder_SONG_ORDER_RELEASE_DATE {
		list = a.svc.ListSongsByRelease
	}
	p, err := list(ctx, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.ListSongsResponse{Page: songPageToProto(p)}), nil
}

func (a *API) ListSongsByArtist(ctx context.Context, req *connect.Request[musicv1.ListSongsByArtistRequest]) (*connect.Response[musicv1.ListSongsByArtistResponse], error) {
	m := req.Msg
	p, err := a.svc.ListSongsByArtist(ctx, m.GetArtist(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.ListSongsByArtistResponse{Page: songPageToProto(p)}), nil
}

func (a *API) SearchSongs(ctx context.Context, req *connect.Request[musicv1.SearchSongsRequest]) (*connect.Response[musicv1.SearchSongsResponse], error) {
	m := req.Msg
	p, err := a.svc.SearchSongs(ctx, m.GetKeyword(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.SearchSongsResponse{Page: songPageToProto(p)}), nil
}

func (a *API) RandomSongs(ctx context.Context, req *connect.Request[musicv1.RandomSongsRequest]) (*connect.Response[musicv1.RandomSongsResponse], error) {
	items, err := a.svc.RandomSongs(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&musicv1.RandomSongsResponse{Items: songsToProto(items)}), nil
}

// ============ 错误 ============

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}

func notFound(what string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(what+" 未找到"))
}
