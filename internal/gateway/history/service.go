// service.go: history BFF 编排层 (user×media + 进度, 全部用 NewMediaRequest 透传 x-user-id)。
package history

import (
	"context"
	"log/slog"

	historyv1 "github.com/bukahou/geass-v3/gen/history/v1"
	"github.com/bukahou/geass-v3/gen/history/v1/historyv1connect"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Service struct {
	hist   historyv1connect.HistoryServiceClient
	logger *slog.Logger
}

func NewService(hist historyv1connect.HistoryServiceClient, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{hist: hist, logger: logger}
}

func (s *Service) List(ctx context.Context, mediaType string, page, pageSize int32) (*historyv1.Page, error) {
	resp, err := s.hist.List(ctx, client.NewMediaRequest(ctx, &historyv1.ListRequest{MediaType: mediaType, Page: page, PageSize: pageSize}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) RecordPlay(ctx context.Context, mediaType string, mediaID int64, episode int32) error {
	_, err := s.hist.RecordPlay(ctx, client.NewMediaRequest(ctx, &historyv1.RecordPlayRequest{MediaType: mediaType, MediaId: mediaID, Episode: episode}))
	return err
}

func (s *Service) UpdateProgress(ctx context.Context, mediaType string, mediaID int64, episode, watchDuration, totalDuration int32) (*historyv1.UpdateProgressResponse, error) {
	resp, err := s.hist.UpdateProgress(ctx, client.NewMediaRequest(ctx, &historyv1.UpdateProgressRequest{
		MediaType:     mediaType,
		MediaId:       mediaID,
		Episode:       episode,
		WatchDuration: watchDuration,
		TotalDuration: totalDuration,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (s *Service) GetProgress(ctx context.Context, mediaType string, mediaID int64) (*historyv1.HistoryItem, error) {
	resp, err := s.hist.GetProgress(ctx, client.NewMediaRequest(ctx, &historyv1.GetProgressRequest{MediaType: mediaType, MediaId: mediaID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Item, nil
}

func (s *Service) GetAnimeEpisodeProgress(ctx context.Context, animeID int64, episode int32) (*historyv1.HistoryItem, error) {
	resp, err := s.hist.GetAnimeEpisodeProgress(ctx, client.NewMediaRequest(ctx, &historyv1.GetAnimeEpisodeProgressRequest{AnimeId: animeID, Episode: episode}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Item, nil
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
