// handler.go: uraanime BFF 的 api 层。
package uraanime

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

var errMissingBody = errors.New("缺少请求体")

type Handler struct {
	svc *Service
}

func NewHandler(media *client.MediaClients) *Handler {
	return &Handler{svc: NewService(media)}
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
