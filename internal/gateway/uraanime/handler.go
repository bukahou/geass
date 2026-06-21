// handler.go: uraanime BFF 的 api 层。
package uraanime

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

var errMissingBody = errors.New("缺少请求体")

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

// ===== 重构端点 (全 POST + body) =====

func (h *Handler) QueryUraAnime(ctx context.Context, request api.QueryUraAnimeRequestObject) (api.QueryUraAnimeResponseObject, error) {
	page, err := h.svc.Query(ctx, request.Body)
	if err != nil {
		return nil, err
	}
	return api.QueryUraAnime200JSONResponse(toUraAnimePageDTO(page)), nil
}

func (h *Handler) QueryUraAnimeUsedTags(ctx context.Context, request api.QueryUraAnimeUsedTagsRequestObject) (api.QueryUraAnimeUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryUraAnimeUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

func (h *Handler) QueryUraAnimeUsedSeries(ctx context.Context, request api.QueryUraAnimeUsedSeriesRequestObject) (api.QueryUraAnimeUsedSeriesResponseObject, error) {
	out, err := h.svc.ListUsedSeries(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryUraAnimeUsedSeries200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) QueryUraAnimeUsedStudios(ctx context.Context, request api.QueryUraAnimeUsedStudiosRequestObject) (api.QueryUraAnimeUsedStudiosResponseObject, error) {
	out, err := h.svc.ListUsedStudios(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryUraAnimeUsedStudios200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) QueryUraAnimeUsedYears(ctx context.Context, request api.QueryUraAnimeUsedYearsRequestObject) (api.QueryUraAnimeUsedYearsResponseObject, error) {
	out, err := h.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryUraAnimeUsedYears200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) GetUraAnimeDetailPost(ctx context.Context, request api.GetUraAnimeDetailPostRequestObject) (api.GetUraAnimeDetailPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	detail, err := h.svc.GetDetail(ctx, request.Body.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetUraAnimeDetailPost404JSONResponse{NotFoundJSONResponse: notFound("里番未找到")}, nil
		}
		return nil, err
	}
	return api.GetUraAnimeDetailPost200JSONResponse(toUraAnimeDetailDTO(detail)), nil
}

func (h *Handler) ViewUraAnimePost(ctx context.Context, request api.ViewUraAnimePostRequestObject) (api.ViewUraAnimePostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	if err := h.svc.IncrementView(ctx, request.Body.Id); err != nil {
		return nil, err
	}
	return api.ViewUraAnimePost204Response{}, nil
}

func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}

func nonNilStrs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
