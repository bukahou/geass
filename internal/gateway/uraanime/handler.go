// handler.go: uraanime BFF 的 api 层。
package uraanime

import (
	"context"
	"log/slog"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Handler struct {
	svc    *Service
	logger *slog.Logger
}

func NewHandler(media *client.MediaClients, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: NewService(media, logger), logger: logger}
}

func (h *Handler) ListUraAnime(ctx context.Context, request api.ListUraAnimeRequestObject) (api.ListUraAnimeResponseObject, error) {
	page, err := h.svc.List(ctx, request.Params)
	if err != nil {
		return nil, err
	}
	return api.ListUraAnime200JSONResponse(toUraAnimePageDTO(page)), nil
}

func (h *Handler) SearchUraAnime(ctx context.Context, request api.SearchUraAnimeRequestObject) (api.SearchUraAnimeResponseObject, error) {
	page, err := h.svc.Search(ctx, request.Params.Keyword, request.Params.Page, request.Params.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchUraAnime200JSONResponse(toUraAnimePageDTO(page)), nil
}

func (h *Handler) GetUraAnimeById(ctx context.Context, request api.GetUraAnimeByIdRequestObject) (api.GetUraAnimeByIdResponseObject, error) {
	detail, err := h.svc.GetDetail(ctx, request.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetUraAnimeById404JSONResponse{NotFoundJSONResponse: notFound("里番未找到")}, nil
		}
		return nil, err
	}
	return api.GetUraAnimeById200JSONResponse(toUraAnimeDetailDTO(detail)), nil
}

func (h *Handler) IncrementUraAnimeView(ctx context.Context, request api.IncrementUraAnimeViewRequestObject) (api.IncrementUraAnimeViewResponseObject, error) {
	if err := h.svc.IncrementView(ctx, request.Id); err != nil {
		return nil, err
	}
	return api.IncrementUraAnimeView204Response{}, nil
}

// ListUraAnimeUsedTags GET /api/uraanime/used-tags — lifan 在用题材标签 (编排 uraanime+tag)。
func (h *Handler) ListUraAnimeUsedTags(ctx context.Context, request api.ListUraAnimeUsedTagsRequestObject) (api.ListUraAnimeUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListUraAnimeUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}
