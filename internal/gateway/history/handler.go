// handler.go: history BFF 的 api 层 (5 端点)。
package history

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass/gen/openapi"
	"github.com/bukahou/geass/internal/gateway/shared"
	v2shared "github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 成人内容门禁复用 v2 的判据表 (v2shared.adultTypes): 写入与按作品查进度对成人类型要求 content:adult,
// 列表不带类型时只查调用者能看到的类型。冻结的 v1 入口门禁与 v2 同级。

type Handler struct {
	svc *Service
}

func NewHandler(hist historyv1connect.HistoryServiceClient) *Handler {
	return &Handler{svc: NewService(hist)}
}

func (h *Handler) RecordPlay(ctx context.Context, request api.RecordPlayRequestObject) (api.RecordPlayResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := v2shared.RequireAdultDownstream(ctx, request.Body.MediaType); err != nil {
		return nil, err
	}
	episode := int32(0)
	if request.Body.Episode != nil {
		episode = *request.Body.Episode
	}
	if err := h.svc.RecordPlay(ctx, request.Body.MediaType, request.Body.MediaId, episode); err != nil {
		return nil, err
	}
	return api.RecordPlay204Response{}, nil
}

func (h *Handler) UpdateProgress(ctx context.Context, request api.UpdateProgressRequestObject) (api.UpdateProgressResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := v2shared.RequireAdultDownstream(ctx, request.Body.MediaType); err != nil {
		return nil, err
	}
	episode := int32(0)
	if request.Body.Episode != nil {
		episode = *request.Body.Episode
	}
	res, err := h.svc.UpdateProgress(ctx, request.Body.MediaType, request.Body.MediaId, episode, request.Body.WatchDuration, request.Body.TotalDuration)
	if err != nil {
		return nil, err
	}
	return api.UpdateProgress200JSONResponse(toProgressResultDTO(res)), nil
}

// ===== 重构端点 (GET→POST body) =====

// QueryHistory POST /api/history/list — 观看历史 (POST body 版)。
func (h *Handler) QueryHistory(ctx context.Context, request api.QueryHistoryRequestObject) (api.QueryHistoryResponseObject, error) {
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
	return api.QueryHistory200JSONResponse(toPageDTO(page)), nil
}

// GetProgressPost POST /api/history/get-progress — 取播放进度 (POST body 版)。
func (h *Handler) GetProgressPost(ctx context.Context, request api.GetProgressPostRequestObject) (api.GetProgressPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := v2shared.RequireAdultDownstream(ctx, request.Body.MediaType); err != nil {
		return nil, err
	}
	item, err := h.svc.GetProgress(ctx, request.Body.MediaType, request.Body.MediaId)
	if err != nil {
		return nil, err
	}
	return api.GetProgressPost200JSONResponse(toItemDTO(item)), nil
}

// GetAnimeEpisodeProgressPost POST /api/history/anime-progress — 取 anime 集进度 (POST body 版)。
func (h *Handler) GetAnimeEpisodeProgressPost(ctx context.Context, request api.GetAnimeEpisodeProgressPostRequestObject) (api.GetAnimeEpisodeProgressPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	item, err := h.svc.GetAnimeEpisodeProgress(ctx, request.Body.AnimeId, request.Body.Episode)
	if err != nil {
		return nil, err
	}
	return api.GetAnimeEpisodeProgressPost200JSONResponse(toItemDTO(item)), nil
}

// visibleTypes 列表的类型过滤: 点名某类 → 先过门禁, 不另传集合; 不点名 → 调用者能看到的全部类型。
func visibleTypes(ctx context.Context, mediaType string) ([]string, error) {
	if mediaType != "" {
		return nil, v2shared.RequireAdultDownstream(ctx, mediaType)
	}
	return v2shared.VisibleDownstreamTypes(ctx), nil
}
