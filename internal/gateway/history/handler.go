// handler.go: history BFF 的 api 层 (5 端点)。
package history

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	"github.com/bukahou/geass-go/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass-go/gen/openapi"
)

type Handler struct {
	svc    *Service
	logger *slog.Logger
}

func NewHandler(hist historyv1connect.HistoryServiceClient, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: NewService(hist, logger), logger: logger}
}

func (h *Handler) ListHistory(ctx context.Context, request api.ListHistoryRequestObject) (api.ListHistoryResponseObject, error) {
	mediaType := ""
	if request.Params.MediaType != nil {
		mediaType = *request.Params.MediaType
	}
	p, ps := resolvePage(request.Params.Page, request.Params.PageSize)
	page, err := h.svc.List(ctx, mediaType, p, ps)
	if err != nil {
		return nil, err
	}
	return api.ListHistory200JSONResponse(toPageDTO(page)), nil
}

func (h *Handler) RecordPlay(ctx context.Context, request api.RecordPlayRequestObject) (api.RecordPlayResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	episode := int32(0)
	if request.Body.Episode != nil {
		episode = *request.Body.Episode
	}
	if err := h.svc.RecordPlay(ctx, request.Body.MediaType, request.Body.MediaId, episode); err != nil {
		return nil, err
	}
	return api.RecordPlay204Response{}, nil
}

func (h *Handler) UpdateProgress(ctx context.Context, request api.UpdateProgressRequestObject) (api.UpdateProgressResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	episode := int32(0)
	if request.Body.Episode != nil {
		episode = *request.Body.Episode
	}
	res, err := h.svc.UpdateProgress(ctx, request.Body.MediaType, request.Body.MediaId, episode, request.Body.WatchDuration, request.Body.TotalDuration)
	if err != nil {
		return nil, err
	}
	return api.UpdateProgress200JSONResponse(toProgressResultDTO(res)), nil
}

func (h *Handler) GetProgress(ctx context.Context, request api.GetProgressRequestObject) (api.GetProgressResponseObject, error) {
	item, err := h.svc.GetProgress(ctx, request.Params.MediaType, request.Params.MediaId)
	if err != nil {
		return nil, err
	}
	return api.GetProgress200JSONResponse(toItemDTO(item)), nil
}

func (h *Handler) GetAnimeEpisodeProgress(ctx context.Context, request api.GetAnimeEpisodeProgressRequestObject) (api.GetAnimeEpisodeProgressResponseObject, error) {
	item, err := h.svc.GetAnimeEpisodeProgress(ctx, request.Params.AnimeId, request.Params.Episode)
	if err != nil {
		return nil, err
	}
	return api.GetAnimeEpisodeProgress200JSONResponse(toItemDTO(item)), nil
}
