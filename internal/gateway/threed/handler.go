// handler.go: threed BFF 的 api 层 (全 POST, 从 request.Body 取参数)。
package threed

import (
	"context"
	"errors"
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

func (h *Handler) ListThreed(ctx context.Context, request api.ListThreedRequestObject) (api.ListThreedResponseObject, error) {
	var page, pageSize *int32
	if request.Body != nil {
		page, pageSize = request.Body.Page, request.Body.PageSize
	}
	p, err := h.svc.List(ctx, page, pageSize)
	if err != nil {
		return nil, err
	}
	return api.ListThreed200JSONResponse(toThreedPageDTO(p)), nil
}

func (h *Handler) RankThreed(ctx context.Context, request api.RankThreedRequestObject) (api.RankThreedResponseObject, error) {
	var order *string
	var page, pageSize *int32
	if request.Body != nil {
		if request.Body.Order != nil {
			order = ptr(string(*request.Body.Order))
		}
		page, pageSize = request.Body.Page, request.Body.PageSize
	}
	p, err := h.svc.Ranking(ctx, order, page, pageSize)
	if err != nil {
		return nil, err
	}
	return api.RankThreed200JSONResponse(toThreedPageDTO(p)), nil
}

func (h *Handler) ListThreedByTags(ctx context.Context, request api.ListThreedByTagsRequestObject) (api.ListThreedByTagsResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	p, err := h.svc.ListByTags(ctx, request.Body.TagIds, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.ListThreedByTags200JSONResponse(toThreedPageDTO(p)), nil
}

func (h *Handler) SearchThreed(ctx context.Context, request api.SearchThreedRequestObject) (api.SearchThreedResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	p, err := h.svc.Search(ctx, request.Body.Keyword, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchThreed200JSONResponse(toThreedPageDTO(p)), nil
}

func (h *Handler) ListThreedUsedTags(ctx context.Context, _ api.ListThreedUsedTagsRequestObject) (api.ListThreedUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListThreedUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

func (h *Handler) GetThreedDetail(ctx context.Context, request api.GetThreedDetailRequestObject) (api.GetThreedDetailResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	detail, err := h.svc.GetDetail(ctx, request.Body.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetThreedDetail404JSONResponse{NotFoundJSONResponse: notFound("3D 视频未找到")}, nil
		}
		return nil, err
	}
	return api.GetThreedDetail200JSONResponse(toThreedDetailDTO(detail)), nil
}

func (h *Handler) IncrementThreedView(ctx context.Context, request api.IncrementThreedViewRequestObject) (api.IncrementThreedViewResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.IncrementView(ctx, request.Body.Id); err != nil {
		return nil, err
	}
	return api.IncrementThreedView204Response{}, nil
}

func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}
