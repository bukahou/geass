// handler.go: av BFF 的 api 层。
package av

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
