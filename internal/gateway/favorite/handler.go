// handler.go: favorite BFF 的 api 层 (6 端点)。
package favorite

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	api "github.com/bukahou/geass/gen/openapi"
	"github.com/bukahou/geass/internal/gateway/shared"
	v2shared "github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 成人内容门禁复用 v2 的判据表 (v2shared.adultTypes): 收藏 / 切换收藏对成人类型要求 content:adult,
// 列表不带类型时只查调用者能看到的类型; 取消收藏与是否已收藏的查询不设门 (不暴露作品内容)。
// 冻结的 v1 入口门禁与 v2 同级。

// v1 的重复收藏 / 取消不存在的收藏对外是 409 / 404 (冻结的 v1 契约行为)。
// favorite 服务本身是幂等的 (回成功 + already_favorited / not_favorited), 由这里映射回 v1 的错误;
// 下游直接回 AlreadyExists / NotFound 的情形 (滚动发布期间的旧版 favorite) 原样透出, 结果相同。
var (
	errAlreadyFavorited = errors.New("已收藏, 不可重复添加")
	errNotFavorited     = errors.New("收藏不存在")
)

type Handler struct {
	svc *Service
}

func NewHandler(fav favoritev1connect.FavoriteServiceClient) *Handler {
	return &Handler{svc: NewService(fav)}
}

func (h *Handler) ToggleFavorite(ctx context.Context, request api.ToggleFavoriteRequestObject) (api.ToggleFavoriteResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := v2shared.RequireAdultDownstream(ctx, request.Body.MediaType); err != nil {
		return nil, err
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
	if err := v2shared.RequireAdultDownstream(ctx, request.Body.MediaType); err != nil {
		return nil, err
	}
	resp, err := h.svc.Add(ctx, request.Body.MediaType, request.Body.MediaId)
	if err != nil {
		return nil, err
	}
	if resp.GetAlreadyFavorited() {
		return nil, connect.NewError(connect.CodeAlreadyExists, errAlreadyFavorited)
	}
	return api.AddFavorite200JSONResponse(toStatusDTO(resp.GetStatus())), nil
}

func (h *Handler) RemoveFavorite(ctx context.Context, request api.RemoveFavoriteRequestObject) (api.RemoveFavoriteResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	resp, err := h.svc.Remove(ctx, request.Body.MediaType, request.Body.MediaId)
	if err != nil {
		return nil, err
	}
	if resp.GetNotFavorited() {
		return nil, connect.NewError(connect.CodeNotFound, errNotFavorited)
	}
	return api.RemoveFavorite200JSONResponse(toStatusDTO(resp.GetStatus())), nil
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
	types, err := visibleTypes(ctx, mediaType)
	if err != nil {
		return nil, err
	}
	p, ps := shared.ResolvePage(pPtr, psPtr)
	page, err := h.svc.List(ctx, mediaType, types, p, ps)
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

// visibleTypes 列表的类型过滤: 点名某类 → 先过门禁, 不另传集合; 不点名 → 调用者能看到的全部类型。
func visibleTypes(ctx context.Context, mediaType string) ([]string, error) {
	if mediaType != "" {
		return nil, v2shared.RequireAdultDownstream(ctx, mediaType)
	}
	return v2shared.VisibleDownstreamTypes(ctx), nil
}
