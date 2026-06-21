// handler.go: av BFF 的 api 层。
package av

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

func (h *Handler) ListAv(ctx context.Context, request api.ListAvRequestObject) (api.ListAvResponseObject, error) {
	page, err := h.svc.ListAv(ctx, request.Params)
	if err != nil {
		return nil, err
	}
	return api.ListAv200JSONResponse(toAvPageDTO(page)), nil
}

func (h *Handler) SearchAv(ctx context.Context, request api.SearchAvRequestObject) (api.SearchAvResponseObject, error) {
	page, err := h.svc.SearchAv(ctx, request.Params.Keyword, request.Params.Page, request.Params.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchAv200JSONResponse(toAvPageDTO(page)), nil
}

func (h *Handler) GetAvById(ctx context.Context, request api.GetAvByIdRequestObject) (api.GetAvByIdResponseObject, error) {
	detail, err := h.svc.GetAv(ctx, request.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetAvById404JSONResponse{NotFoundJSONResponse: notFound("AV 未找到")}, nil
		}
		return nil, err
	}
	return api.GetAvById200JSONResponse(toAvDetailDTO(detail)), nil
}

func (h *Handler) IncrementAvView(ctx context.Context, request api.IncrementAvViewRequestObject) (api.IncrementAvViewResponseObject, error) {
	if err := h.svc.IncrementView(ctx, request.Id); err != nil {
		return nil, err
	}
	return api.IncrementAvView204Response{}, nil
}

// ListAvUsedTags GET /api/av/used-tags — av 在用题材标签 (编排 av+tag)。
func (h *Handler) ListAvUsedTags(ctx context.Context, request api.ListAvUsedTagsRequestObject) (api.ListAvUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListAvUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

// ListAvActresses GET /api/av/actresses — av 演员列表 (单视频, 无需换名)。
func (h *Handler) ListAvActresses(ctx context.Context, request api.ListAvActressesRequestObject) (api.ListAvActressesResponseObject, error) {
	actresses, err := h.svc.ListActresses(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListAvActresses200JSONResponse(actresses), nil
}

// ===== 重构端点 (全 POST + body) =====

func (h *Handler) QueryAv(ctx context.Context, request api.QueryAvRequestObject) (api.QueryAvResponseObject, error) {
	page, err := h.svc.Query(ctx, request.Body)
	if err != nil {
		return nil, err
	}
	return api.QueryAv200JSONResponse(toAvPageDTO(page)), nil
}

func (h *Handler) QueryAvUsedTags(ctx context.Context, request api.QueryAvUsedTagsRequestObject) (api.QueryAvUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAvUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

func (h *Handler) QueryAvUsedActresses(ctx context.Context, request api.QueryAvUsedActressesRequestObject) (api.QueryAvUsedActressesResponseObject, error) {
	out, err := h.svc.ListActresses(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAvUsedActresses200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) QueryAvUsedMakers(ctx context.Context, request api.QueryAvUsedMakersRequestObject) (api.QueryAvUsedMakersResponseObject, error) {
	out, err := h.svc.ListUsedMakers(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAvUsedMakers200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) QueryAvUsedYears(ctx context.Context, request api.QueryAvUsedYearsRequestObject) (api.QueryAvUsedYearsResponseObject, error) {
	out, err := h.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAvUsedYears200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) GetAvDetailPost(ctx context.Context, request api.GetAvDetailPostRequestObject) (api.GetAvDetailPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	detail, err := h.svc.GetAv(ctx, request.Body.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetAvDetailPost404JSONResponse{NotFoundJSONResponse: notFound("AV 未找到")}, nil
		}
		return nil, err
	}
	return api.GetAvDetailPost200JSONResponse(toAvDetailDTO(detail)), nil
}

func (h *Handler) ViewAvPost(ctx context.Context, request api.ViewAvPostRequestObject) (api.ViewAvPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	if err := h.svc.IncrementView(ctx, request.Body.Id); err != nil {
		return nil, err
	}
	return api.ViewAvPost204Response{}, nil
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
