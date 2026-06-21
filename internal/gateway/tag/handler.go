// handler.go: tag BFF 的 api 层。实现 StrictServerInterface 的 ListTags。
package tag

import (
	"context"
	"log/slog"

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

// ListTags GET /api/tags — 标签列表 (可按资源类型过滤)。
func (h *Handler) ListTags(ctx context.Context, request api.ListTagsRequestObject) (api.ListTagsResponseObject, error) {
	tags, err := h.svc.List(ctx, request.Params.Type)
	if err != nil {
		return nil, err
	}
	return api.ListTags200JSONResponse(toTagDTOs(tags)), nil
}

// QueryTags POST /api/tags — 标签列表 (POST body 版)。
func (h *Handler) QueryTags(ctx context.Context, request api.QueryTagsRequestObject) (api.QueryTagsResponseObject, error) {
	var typ *string
	if request.Body != nil {
		typ = request.Body.Type
	}
	tags, err := h.svc.List(ctx, typ)
	if err != nil {
		return nil, err
	}
	return api.QueryTags200JSONResponse(toTagDTOs(tags)), nil
}
