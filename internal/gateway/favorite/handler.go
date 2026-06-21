// handler.go: favorite BFF 的 api 层 (6 端点)。
package favorite

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	"github.com/bukahou/geass-v3/gen/favorite/v1/favoritev1connect"
	api "github.com/bukahou/geass-v3/gen/openapi"
)

type Handler struct {
	svc    *Service
	logger *slog.Logger
}

func NewHandler(fav favoritev1connect.FavoriteServiceClient, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: NewService(fav, logger), logger: logger}
}

func (h *Handler) ListFavorites(ctx context.Context, request api.ListFavoritesRequestObject) (api.ListFavoritesResponseObject, error) {
	mediaType := ""
	if request.Params.MediaType != nil {
		mediaType = *request.Params.MediaType
	}
	p, ps := resolvePage(request.Params.Page, request.Params.PageSize)
	page, err := h.svc.List(ctx, mediaType, p, ps)
	if err != nil {
		return nil, err
	}
	return api.ListFavorites200JSONResponse(toPageDTO(page)), nil
}

func (h *Handler) ToggleFavorite(ctx context.Context, request api.ToggleFavoriteRequestObject) (api.ToggleFavoriteResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	st, err := h.svc.Toggle(ctx, request.Body.MediaType, request.Body.MediaId)
	if err != nil {
		return nil, err
	}
	return api.ToggleFavorite200JSONResponse(toStatusDTO(st)), nil
}

func (h *Handler) AddFavorite(ctx context.Context, request api.AddFavoriteRequestObject) (api.AddFavoriteResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	st, err := h.svc.Add(ctx, request.Body.MediaType, request.Body.MediaId)
	if err != nil {
		return nil, err
	}
	return api.AddFavorite200JSONResponse(toStatusDTO(st)), nil
}

func (h *Handler) RemoveFavorite(ctx context.Context, request api.RemoveFavoriteRequestObject) (api.RemoveFavoriteResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	st, err := h.svc.Remove(ctx, request.Body.MediaType, request.Body.MediaId)
	if err != nil {
		return nil, err
	}
	return api.RemoveFavorite200JSONResponse(toStatusDTO(st)), nil
}

func (h *Handler) CheckFavorite(ctx context.Context, request api.CheckFavoriteRequestObject) (api.CheckFavoriteResponseObject, error) {
	st, err := h.svc.Check(ctx, request.Params.MediaType, request.Params.MediaId)
	if err != nil {
		return nil, err
	}
	return api.CheckFavorite200JSONResponse(toStatusDTO(st)), nil
}

// QueryFavorites POST /api/favorite/list — 收藏列表 (POST body 版)。
func (h *Handler) QueryFavorites(ctx context.Context, request api.QueryFavoritesRequestObject) (api.QueryFavoritesResponseObject, error) {
	mediaType := ""
	var pPtr, psPtr *int32
	if request.Body != nil {
		if request.Body.MediaType != nil {
			mediaType = *request.Body.MediaType
		}
		pPtr, psPtr = request.Body.Page, request.Body.PageSize
	}
	p, ps := resolvePage(pPtr, psPtr)
	page, err := h.svc.List(ctx, mediaType, p, ps)
	if err != nil {
		return nil, err
	}
	return api.QueryFavorites200JSONResponse(toPageDTO(page)), nil
}

// CheckFavoritePost POST /api/favorite/check — 单个是否已收藏 (POST body 版)。
func (h *Handler) CheckFavoritePost(ctx context.Context, request api.CheckFavoritePostRequestObject) (api.CheckFavoritePostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	st, err := h.svc.Check(ctx, request.Body.MediaType, request.Body.MediaId)
	if err != nil {
		return nil, err
	}
	return api.CheckFavoritePost200JSONResponse(toStatusDTO(st)), nil
}

func (h *Handler) BatchCheckFavorites(ctx context.Context, request api.BatchCheckFavoritesRequestObject) (api.BatchCheckFavoritesResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	ids, err := h.svc.BatchCheck(ctx, request.Body.MediaType, request.Body.MediaIds)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return api.BatchCheckFavorites200JSONResponse(api.BatchCheckResult{FavoritedIds: ids}), nil
}
