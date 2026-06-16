// handler.go 是 drama BFF 的 api 层: 实现 StrictServerInterface 的 drama 7 个方法。
// 跟 anime/handler.go 平行。
package drama

import (
	"context"
	"log/slog"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// Handler 实现 StrictServerInterface 的 drama 子集。
// 通过 Go struct embedding 组合进 gateway 的总 Server (见 server.go)。
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler 构造 drama BFF handler。
func NewHandler(media *client.MediaClients, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		svc:    NewService(media, logger),
		logger: logger,
	}
}

// GetDramaById GET /api/drama/{id} — 详情 (含 episodes + tagIds)。
func (h *Handler) GetDramaById(ctx context.Context, request api.GetDramaByIdRequestObject) (api.GetDramaByIdResponseObject, error) {
	detail, err := h.svc.GetDetail(ctx, request.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetDramaById404JSONResponse{NotFoundJSONResponse: notFound("drama 未找到")}, nil
		}
		return nil, err
	}
	return api.GetDramaById200JSONResponse(toDramaDetailDTO(detail)), nil
}

// ListDrama GET /api/drama — 按 query 分发的统一列表。
func (h *Handler) ListDrama(ctx context.Context, request api.ListDramaRequestObject) (api.ListDramaResponseObject, error) {
	page, err := h.svc.List(ctx, request.Params)
	if err != nil {
		return nil, err
	}
	return api.ListDrama200JSONResponse(toDramaPageDTO(page)), nil
}

// SearchDrama GET /api/drama/search — 关键词搜索。
func (h *Handler) SearchDrama(ctx context.Context, request api.SearchDramaRequestObject) (api.SearchDramaResponseObject, error) {
	page, err := h.svc.Search(ctx, request.Params.Keyword, request.Params.Page, request.Params.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchDrama200JSONResponse(toDramaPageDTO(page)), nil
}

// RankDrama GET /api/drama/ranking — 排行榜。
func (h *Handler) RankDrama(ctx context.Context, request api.RankDramaRequestObject) (api.RankDramaResponseObject, error) {
	page, err := h.svc.Rank(ctx, request.Params.By, request.Params.Page, request.Params.PageSize)
	if err != nil {
		return nil, err
	}
	return api.RankDrama200JSONResponse(toDramaPageDTO(page)), nil
}

// ListDramaEpisodes GET /api/drama/{id}/episodes — 所有集。
func (h *Handler) ListDramaEpisodes(ctx context.Context, request api.ListDramaEpisodesRequestObject) (api.ListDramaEpisodesResponseObject, error) {
	episodes, err := h.svc.ListEpisodes(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	return api.ListDramaEpisodes200JSONResponse(toDramaEpisodeDTOs(episodes)), nil
}

// GetDramaEpisode GET /api/drama/{id}/episodes/{num} — 指定集。
func (h *Handler) GetDramaEpisode(ctx context.Context, request api.GetDramaEpisodeRequestObject) (api.GetDramaEpisodeResponseObject, error) {
	episode, err := h.svc.GetEpisode(ctx, request.Id, request.Num)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetDramaEpisode404JSONResponse{NotFoundJSONResponse: notFound("drama 集未找到")}, nil
		}
		return nil, err
	}
	return api.GetDramaEpisode200JSONResponse(toDramaEpisodeDTO(episode)), nil
}

// IncrementDramaView POST /api/drama/{id}/view — 观看数 +1。
func (h *Handler) IncrementDramaView(ctx context.Context, request api.IncrementDramaViewRequestObject) (api.IncrementDramaViewResponseObject, error) {
	if err := h.svc.IncrementView(ctx, request.Id); err != nil {
		return nil, err
	}
	return api.IncrementDramaView204Response{}, nil
}

// ListDramaUsedTags GET /api/drama/used-tags — drama 在用题材标签 (编排 drama+tag)。
func (h *Handler) ListDramaUsedTags(ctx context.Context, request api.ListDramaUsedTagsRequestObject) (api.ListDramaUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListDramaUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

// ListDramaUsedCountries GET /api/drama/used-countries — drama 在用地区 code。
func (h *Handler) ListDramaUsedCountries(ctx context.Context, request api.ListDramaUsedCountriesRequestObject) (api.ListDramaUsedCountriesResponseObject, error) {
	countries, err := h.svc.ListUsedCountries(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListDramaUsedCountries200JSONResponse(countries), nil
}

// notFound 构造 404 响应体 (code=not_found + 中文 message)。
func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}
