// handler.go 是 album BFF 的 api 层: 实现 StrictServerInterface 的 album 方法 (旧表 albums)。
package album

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi"
	"github.com/bukahou/geass/internal/gateway/client"
)

var errMissingBody = errors.New("缺少请求体")

type Handler struct {
	svc *Service
}

func NewHandler(media *client.MediaClients) *Handler {
	return &Handler{svc: NewService(media)}
}

// RandomAlbums GET /api/albums/random
func (h *Handler) RandomAlbums(ctx context.Context, request api.RandomAlbumsRequestObject) (api.RandomAlbumsResponseObject, error) {
	albums, err := h.svc.RandomAlbums(ctx, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	return api.RandomAlbums200JSONResponse(toAlbumDTOs(albums)), nil
}

// ===== 重构端点 (全 POST + body) =====

func (h *Handler) QueryAlbums(ctx context.Context, request api.QueryAlbumsRequestObject) (api.QueryAlbumsResponseObject, error) {
	page, err := h.svc.Query(ctx, request.Body)
	if err != nil {
		return nil, err
	}
	return api.QueryAlbums200JSONResponse(toAlbumPageDTO(page)), nil
}

func (h *Handler) GetAlbumDetailPost(ctx context.Context, request api.GetAlbumDetailPostRequestObject) (api.GetAlbumDetailPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	detail, err := h.svc.GetAlbum(ctx, request.Body.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetAlbumDetailPost404JSONResponse{NotFoundJSONResponse: notFound("专辑未找到")}, nil
		}
		return nil, err
	}
	return api.GetAlbumDetailPost200JSONResponse(toAlbumDetailDTO(detail)), nil
}

func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}
