// handler.go: clip BFF 的 api 层 (全 POST, 从 request.Body 取参数)。
package clip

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

func (h *Handler) ListClip(ctx context.Context, request api.ListClipRequestObject) (api.ListClipResponseObject, error) {
	var page, pageSize *int32
	if request.Body != nil {
		page, pageSize = request.Body.Page, request.Body.PageSize
	}
	p, err := h.svc.List(ctx, page, pageSize)
	if err != nil {
		return nil, err
	}
	return api.ListClip200JSONResponse(toClipPageDTO(p)), nil
}

func (h *Handler) RankClip(ctx context.Context, request api.RankClipRequestObject) (api.RankClipResponseObject, error) {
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
	return api.RankClip200JSONResponse(toClipPageDTO(p)), nil
}

func (h *Handler) ListClipByTags(ctx context.Context, request api.ListClipByTagsRequestObject) (api.ListClipByTagsResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	p, err := h.svc.ListByTags(ctx, request.Body.TagIds, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.ListClipByTags200JSONResponse(toClipPageDTO(p)), nil
}

func (h *Handler) ListClipByActor(ctx context.Context, request api.ListClipByActorRequestObject) (api.ListClipByActorResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	p, err := h.svc.ListByActor(ctx, request.Body.Actor, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.ListClipByActor200JSONResponse(toClipPageDTO(p)), nil
}

func (h *Handler) SearchClip(ctx context.Context, request api.SearchClipRequestObject) (api.SearchClipResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	p, err := h.svc.Search(ctx, request.Body.Keyword, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchClip200JSONResponse(toClipPageDTO(p)), nil
}

func (h *Handler) ListClipUsedTags(ctx context.Context, _ api.ListClipUsedTagsRequestObject) (api.ListClipUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListClipUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

func (h *Handler) ListClipUsedActors(ctx context.Context, _ api.ListClipUsedActorsRequestObject) (api.ListClipUsedActorsResponseObject, error) {
	actors, err := h.svc.ListUsedActors(ctx)
	if err != nil {
		return nil, err
	}
	if actors == nil {
		actors = []string{}
	}
	return api.ListClipUsedActors200JSONResponse(actors), nil
}

func (h *Handler) GetClipDetail(ctx context.Context, request api.GetClipDetailRequestObject) (api.GetClipDetailResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	detail, err := h.svc.GetDetail(ctx, request.Body.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetClipDetail404JSONResponse{NotFoundJSONResponse: notFound("短剧未找到")}, nil
		}
		return nil, err
	}
	return api.GetClipDetail200JSONResponse(toClipDetailDTO(detail)), nil
}

func (h *Handler) IncrementClipView(ctx context.Context, request api.IncrementClipViewRequestObject) (api.IncrementClipViewResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.IncrementView(ctx, request.Body.Id); err != nil {
		return nil, err
	}
	return api.IncrementClipView204Response{}, nil
}

func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}
