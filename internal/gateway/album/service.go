// service.go 是 album BFF 的编排层 (Album + Track 两组下游调用)。
package album

import (
	"context"

	albumv1 "github.com/bukahou/geass-v3/gen/media/album/v1"
	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
	"github.com/bukahou/geass-v3/internal/gateway/shared"
)

type Service struct {
	media *client.MediaClients
}

func NewService(media *client.MediaClients) *Service {
	return &Service{media: media}
}

// ===== Album 级 =====

func (s *Service) RandomAlbums(ctx context.Context, limit *int32) ([]*albumv1.Album, error) {
	resp, err := s.media.Album.RandomAlbums(ctx, client.NewMediaRequest(ctx, &albumv1.RandomAlbumsRequest{Limit: resolveLimit(limit)}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Items, nil
}

func (s *Service) GetAlbum(ctx context.Context, id int64) (*albumv1.AlbumDetail, error) {
	resp, err := s.media.Album.GetByID(ctx, client.NewMediaRequest(ctx, &albumv1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

// Query 重构后统一筛选入口: 可组合 body 1:1 转下游 album.Query (album 无 tag)。
func (s *Service) Query(ctx context.Context, in *api.AlbumQueryInput) (*albumv1.AlbumPage, error) {
	if in == nil {
		in = &api.AlbumQueryInput{}
	}
	p, ps := shared.ResolvePage(in.Page, in.PageSize)
	req := &albumv1.QueryRequest{Page: p, PageSize: ps}
	if in.Category != nil {
		req.Category = *in.Category
	}
	if in.Keyword != nil {
		req.Keyword = *in.Keyword
	}
	if in.Order != nil {
		req.OrderBy = albumOrderFromStr(string(*in.Order))
	}
	resp, err := s.media.Album.Query(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

// albumOrderFromStr 字符串 → 下游 OrderField (默认 play_count)。
func albumOrderFromStr(s string) albumv1.OrderField {
	switch s {
	case "favorite":
		return albumv1.OrderField_ORDER_FIELD_FAVORITE_COUNT
	case "release":
		return albumv1.OrderField_ORDER_FIELD_RELEASE_DATE
	default:
		return albumv1.OrderField_ORDER_FIELD_PLAY_COUNT
	}
}

// ===== Track 级 =====

func (s *Service) SearchTracks(ctx context.Context, keyword string, page, pageSize *int32) (*albumv1.TrackPage, error) {
	p, ps := shared.ResolvePage(page, pageSize)
	resp, err := s.media.Album.SearchTracksByTitle(ctx, client.NewMediaRequest(ctx, &albumv1.SearchTracksByTitleRequest{
		Title:    keyword,
		Page:     p,
		PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) RandomTracks(ctx context.Context, limit *int32) ([]*albumv1.Track, error) {
	resp, err := s.media.Album.RandomTracks(ctx, client.NewMediaRequest(ctx, &albumv1.RandomTracksRequest{Limit: resolveLimit(limit)}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Tracks, nil
}

func (s *Service) GetTrack(ctx context.Context, id int64) (*albumv1.TrackDetail, error) {
	resp, err := s.media.Album.GetTrackByID(ctx, client.NewMediaRequest(ctx, &albumv1.GetTrackByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

// ===== 工具 =====

func resolveLimit(limit *int32) int32 {
	if limit != nil && *limit > 0 {
		return *limit
	}
	return 12
}
