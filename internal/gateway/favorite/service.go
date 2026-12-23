// service.go: favorite BFF 编排层 (user×media, 全部用 NewMediaRequest 透传 x-user-id)。
package favorite

import (
	"context"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	"github.com/bukahou/geass/internal/gateway/client"
	v2shared "github.com/bukahou/geass/internal/gateway/v2/shared"
)

type Service struct {
	fav favoritev1connect.FavoriteServiceClient
}

func NewService(fav favoritev1connect.FavoriteServiceClient) *Service {
	return &Service{fav: fav}
}

func (s *Service) List(ctx context.Context, mediaType string, mediaTypes []string, page, pageSize int32) (*favoritev1.Page, error) {
	resp, err := s.fav.List(ctx, client.NewMediaRequest(ctx, &favoritev1.ListRequest{MediaType: mediaType, MediaTypes: mediaTypes, Page: page, PageSize: pageSize}))
	if err != nil {
		return nil, err
	}
	// 整页一部的作品信息都没取到 → 报错, ⛔ 不给一页没有标题的条目; 只缺一部分时照旧返回
	items, fetched := resp.Msg.GetPage().GetItems(), 0
	for _, it := range items {
		if it.GetMediaInfo() != nil {
			fetched++
		}
	}
	var fails v2shared.Failures
	v2shared.AddUnfetched(ctx, &fails, "v1.favorite.list", items)
	if err := fails.ErrIfEmpty(fetched); err != nil {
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

func (s *Service) Add(ctx context.Context, mediaType string, mediaID int64) (*favoritev1.AddResponse, error) {
	resp, err := s.fav.Add(ctx, client.NewMediaRequest(ctx, &favoritev1.AddRequest{MediaType: mediaType, MediaId: mediaID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (s *Service) Remove(ctx context.Context, mediaType string, mediaID int64) (*favoritev1.RemoveResponse, error) {
	resp, err := s.fav.Remove(ctx, client.NewMediaRequest(ctx, &favoritev1.RemoveRequest{MediaType: mediaType, MediaId: mediaID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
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
