// handler.go 是 album BFF 的 api 层: 实现 StrictServerInterface 的 album+track 方法。
package album

import (
	"context"
	"log/slog"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-go/gen/openapi"
	"github.com/bukahou/geass-go/internal/gateway/client"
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

func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}
