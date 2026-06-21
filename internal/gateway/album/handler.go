// handler.go 是 album BFF 的 api 层: 实现 StrictServerInterface 的 album+track 方法。
package album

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

// ListAlbums GET /api/albums
func (h *Handler) ListAlbums(ctx context.Context, request api.ListAlbumsRequestObject) (api.ListAlbumsResponseObject, error) {
	page, err := h.svc.ListAlbums(ctx, request.Params)
	if err != nil {
		return nil, err
	}
	return api.ListAlbums200JSONResponse(toAlbumPageDTO(page)), nil
}

// SearchAlbums GET /api/albums/search
func (h *Handler) SearchAlbums(ctx context.Context, request api.SearchAlbumsRequestObject) (api.SearchAlbumsResponseObject, error) {
	page, err := h.svc.SearchAlbums(ctx, request.Params.Keyword, request.Params.By, request.Params.Page, request.Params.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchAlbums200JSONResponse(toAlbumPageDTO(page)), nil
}

// RandomAlbums GET /api/albums/random
func (h *Handler) RandomAlbums(ctx context.Context, request api.RandomAlbumsRequestObject) (api.RandomAlbumsResponseObject, error) {
	albums, err := h.svc.RandomAlbums(ctx, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	return api.RandomAlbums200JSONResponse(toAlbumDTOs(albums)), nil
}

// GetAlbumById GET /api/albums/{id}
func (h *Handler) GetAlbumById(ctx context.Context, request api.GetAlbumByIdRequestObject) (api.GetAlbumByIdResponseObject, error) {
	detail, err := h.svc.GetAlbum(ctx, request.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetAlbumById404JSONResponse{NotFoundJSONResponse: notFound("专辑未找到")}, nil
		}
		return nil, err
	}
	return api.GetAlbumById200JSONResponse(toAlbumDetailDTO(detail)), nil
}

// SearchTracks GET /api/tracks/search
func (h *Handler) SearchTracks(ctx context.Context, request api.SearchTracksRequestObject) (api.SearchTracksResponseObject, error) {
	page, err := h.svc.SearchTracks(ctx, request.Params.Keyword, request.Params.Page, request.Params.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchTracks200JSONResponse(toTrackPageDTO(page)), nil
}

// RandomTracks GET /api/tracks/random
func (h *Handler) RandomTracks(ctx context.Context, request api.RandomTracksRequestObject) (api.RandomTracksResponseObject, error) {
	tracks, err := h.svc.RandomTracks(ctx, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	return api.RandomTracks200JSONResponse(toTrackDTOs(tracks)), nil
}

// GetTrackById GET /api/tracks/{id}
func (h *Handler) GetTrackById(ctx context.Context, request api.GetTrackByIdRequestObject) (api.GetTrackByIdResponseObject, error) {
	detail, err := h.svc.GetTrack(ctx, request.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetTrackById404JSONResponse{NotFoundJSONResponse: notFound("音轨未找到")}, nil
		}
		return nil, err
	}
	return api.GetTrackById200JSONResponse(toTrackDetailDTO(detail)), nil
}

// ===== 重构端点 (全 POST + body) =====

func (h *Handler) QueryAlbums(ctx context.Context, request api.QueryAlbumsRequestObject) (api.QueryAlbumsResponseObject, error) {
	page, err := h.svc.Query(ctx, request.Body)
	if err != nil {
		return nil, err
	}
	return api.QueryAlbums200JSONResponse(toAlbumPageDTO(page)), nil
}

func (h *Handler) QueryAlbumsUsedCategories(ctx context.Context, request api.QueryAlbumsUsedCategoriesRequestObject) (api.QueryAlbumsUsedCategoriesResponseObject, error) {
	out, err := h.svc.ListUsedCategories(ctx)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []string{}
	}
	return api.QueryAlbumsUsedCategories200JSONResponse(out), nil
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
