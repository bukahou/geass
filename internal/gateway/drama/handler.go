// handler.go 是 drama BFF 的 api 层: 实现 StrictServerInterface 的 drama 7 个方法。
// 跟 anime/handler.go 平行。
package drama

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

var errMissingBody = errors.New("缺少请求体")

// Handler 实现 StrictServerInterface 的 drama 子集。
// 通过 Go struct embedding 组合进 gateway 的总 Server (见 server.go)。
type Handler struct {
	svc *Service
}

// NewHandler 构造 drama BFF handler。
func NewHandler(media *client.MediaClients) *Handler {
	return &Handler{
		svc: NewService(media),
	}
}

// ===== 重构端点 (全 POST + body) =====

func (h *Handler) QueryDrama(ctx context.Context, request api.QueryDramaRequestObject) (api.QueryDramaResponseObject, error) {
	page, err := h.svc.Query(ctx, request.Body)
	if err != nil {
		return nil, err
	}
	return api.QueryDrama200JSONResponse(toDramaPageDTO(page)), nil
}

func (h *Handler) QueryDramaUsedTags(ctx context.Context, request api.QueryDramaUsedTagsRequestObject) (api.QueryDramaUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryDramaUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

func (h *Handler) QueryDramaUsedCountries(ctx context.Context, request api.QueryDramaUsedCountriesRequestObject) (api.QueryDramaUsedCountriesResponseObject, error) {
	out, err := h.svc.ListUsedCountries(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryDramaUsedCountries200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) QueryDramaUsedYears(ctx context.Context, request api.QueryDramaUsedYearsRequestObject) (api.QueryDramaUsedYearsResponseObject, error) {
	out, err := h.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryDramaUsedYears200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) GetDramaDetailPost(ctx context.Context, request api.GetDramaDetailPostRequestObject) (api.GetDramaDetailPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	detail, err := h.svc.GetDetail(ctx, request.Body.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetDramaDetailPost404JSONResponse{NotFoundJSONResponse: notFound("影视剧未找到")}, nil
		}
		return nil, err
	}
	return api.GetDramaDetailPost200JSONResponse(toDramaDetailDTO(detail)), nil
}

func (h *Handler) ViewDramaPost(ctx context.Context, request api.ViewDramaPostRequestObject) (api.ViewDramaPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	if err := h.svc.IncrementView(ctx, request.Body.Id); err != nil {
		return nil, err
	}
	return api.ViewDramaPost204Response{}, nil
}

// notFound 构造 404 响应体 (code=not_found + 中文 message)。
func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}

func nonNilStrs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
