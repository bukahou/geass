// service.go: history BFF 编排层 (user×media + 进度, 全部用 NewMediaRequest 透传 x-user-id)。
package history

import (
	"context"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	"github.com/bukahou/geass/internal/gateway/client"
	v2shared "github.com/bukahou/geass/internal/gateway/v2/shared"
)

type Service struct {
	hist historyv1connect.HistoryServiceClient
}

func NewService(hist historyv1connect.HistoryServiceClient) *Service {
	return &Service{hist: hist}
}

func (s *Service) List(ctx context.Context, mediaType string, mediaTypes []string, page, pageSize int32) (*historyv1.Page, error) {
	resp, err := s.hist.List(ctx, client.NewMediaRequest(ctx, &historyv1.ListRequest{MediaType: mediaType, MediaTypes: mediaTypes, Page: page, PageSize: pageSize}))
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
	v2shared.AddUnfetched(ctx, &fails, "v1.history.list", items)
	if err := fails.ErrIfEmpty(fetched); err != nil {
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
	return client.ProgressItemOrError(mediaType, resp.Msg)
}

func (s *Service) GetAnimeEpisodeProgress(ctx context.Context, animeID int64, episode int32) (*historyv1.HistoryItem, error) {
	resp, err := s.hist.GetAnimeEpisodeProgress(ctx, client.NewMediaRequest(ctx, &historyv1.GetAnimeEpisodeProgressRequest{AnimeId: animeID, Episode: episode}))
	if err != nil {
		return nil, err
	}
	return client.EpisodeProgressItemOrError(resp.Msg)
}
