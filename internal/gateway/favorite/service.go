// service.go: favorite BFF 编排层 (user×media, 全部用 NewMediaRequest 透传 x-user-id)。
package favorite

import (
	"context"
	"log/slog"

	"github.com/bukahou/geass-v3/gen/favorite/v1/favoritev1connect"
	favoritev1 "github.com/bukahou/geass-v3/gen/favorite/v1"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Service struct {
	fav    favoritev1connect.FavoriteServiceClient
	logger *slog.Logger
}

func NewService(fav favoritev1connect.FavoriteServiceClient, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{fav: fav, logger: logger}
}

func (s *Service) List(ctx context.Context, mediaType string, page, pageSize int32) (*favoritev1.Page, error) {
	resp, err := s.fav.List(ctx, client.NewMediaRequest(ctx, &favoritev1.ListRequest{MediaType: mediaType, Page: page, PageSize: pageSize}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) Toggle(ctx context.Context, mediaType string, mediaID int64) (*favoritev1.FavoriteStatus, error) {
	resp, err := s.fav.Toggle(ctx, client.NewMediaRequest(ctx, &favoritev1.ToggleRequest{MediaType: mediaType, MediaId: mediaID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Status, nil
}

func (s *Service) Add(ctx context.Context, mediaType string, mediaID int64) (*favoritev1.FavoriteStatus, error) {
	resp, err := s.fav.Add(ctx, client.NewMediaRequest(ctx, &favoritev1.AddRequest{MediaType: mediaType, MediaId: mediaID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Status, nil
}

func (s *Service) Remove(ctx context.Context, mediaType string, mediaID int64) (*favoritev1.FavoriteStatus, error) {
	resp, err := s.fav.Remove(ctx, client.NewMediaRequest(ctx, &favoritev1.RemoveRequest{MediaType: mediaType, MediaId: mediaID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Status, nil
}

func (s *Service) Check(ctx context.Context, mediaType string, mediaID int64) (*favoritev1.FavoriteStatus, error) {
	resp, err := s.fav.Check(ctx, client.NewMediaRequest(ctx, &favoritev1.CheckRequest{MediaType: mediaType, MediaId: mediaID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Status, nil
}

func (s *Service) BatchCheck(ctx context.Context, mediaType string, mediaIDs []int64) ([]int64, error) {
	resp, err := s.fav.BatchCheck(ctx, client.NewMediaRequest(ctx, &favoritev1.BatchCheckRequest{MediaType: mediaType, MediaIds: mediaIDs}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.FavoritedIds, nil
}

func resolvePage(page, pageSize *int32) (int32, int32) {
	p := int32(1)
	if page != nil && *page > 0 {
		p = *page
	}
	ps := int32(20)
	if pageSize != nil && *pageSize > 0 {
		ps = *pageSize
	}
	return p, ps
}
