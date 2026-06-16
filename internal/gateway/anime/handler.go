// handler.go 是 anime BFF 的 api 层: 实现 oapi-codegen 生成的 StrictServerInterface
// 中 anime 那 7 个方法。
//
// 三层分工:
//   - handler (本文件): 拿生成的强类型 request → 调 service 编排 → 调 mapper 转 DTO → 返回 ResponseObject
//   - service (service.go): query 分发 + 调下游
//   - mapper (mapper.go): proto → 对外 DTO 防腐
//
// 错误处理分工:
//   - 契约里明确定义了 4xx 的端点 (GetAnimeById / GetAnimeEpisode 的 404): 返回类型化 4xx response
//   - 其余错误: 直接透出 connect error, 由 server.go 的 ResponseErrorHandlerFunc 统一映射 HTTP code + Error body
package anime

import (
	"context"
	"log/slog"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// Handler 实现 StrictServerInterface 的 anime 子集。
// 通过 Go struct embedding 组合进 gateway 的总 Server (见 server.go)。
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler 构造 anime BFF handler。
func NewHandler(media *client.MediaClients, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		svc:    NewService(media, logger),
		logger: logger,
	}
}

// GetAnimeById GET /api/anime/{id} — 详情 (含 episodes + tagIds)。
func (h *Handler) GetAnimeById(ctx context.Context, request api.GetAnimeByIdRequestObject) (api.GetAnimeByIdResponseObject, error) {
	detail, err := h.svc.GetDetail(ctx, request.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetAnimeById404JSONResponse{NotFoundJSONResponse: notFound("anime 未找到")}, nil
		}
		return nil, err
	}
	return api.GetAnimeById200JSONResponse(toAnimeDetailDTO(detail)), nil
}

// ListAnime GET /api/anime — 按 query 分发的统一列表。
func (h *Handler) ListAnime(ctx context.Context, request api.ListAnimeRequestObject) (api.ListAnimeResponseObject, error) {
	page, err := h.svc.List(ctx, request.Params)
	if err != nil {
		return nil, err
	}
	return api.ListAnime200JSONResponse(toAnimePageDTO(page)), nil
}

// SearchAnime GET /api/anime/search — 关键词搜索。
func (h *Handler) SearchAnime(ctx context.Context, request api.SearchAnimeRequestObject) (api.SearchAnimeResponseObject, error) {
	page, err := h.svc.Search(ctx, request.Params.Keyword, request.Params.Page, request.Params.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchAnime200JSONResponse(toAnimePageDTO(page)), nil
}

// RankAnime GET /api/anime/ranking — 排行榜。
func (h *Handler) RankAnime(ctx context.Context, request api.RankAnimeRequestObject) (api.RankAnimeResponseObject, error) {
	page, err := h.svc.Rank(ctx, request.Params.By, request.Params.Page, request.Params.PageSize)
	if err != nil {
		return nil, err
	}
	return api.RankAnime200JSONResponse(toAnimePageDTO(page)), nil
}

// ListAnimeEpisodes GET /api/anime/{id}/episodes — 所有集。
func (h *Handler) ListAnimeEpisodes(ctx context.Context, request api.ListAnimeEpisodesRequestObject) (api.ListAnimeEpisodesResponseObject, error) {
	episodes, err := h.svc.ListEpisodes(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	return api.ListAnimeEpisodes200JSONResponse(toEpisodeDTOs(episodes)), nil
}

// GetAnimeEpisode GET /api/anime/{id}/episodes/{num} — 指定集。
func (h *Handler) GetAnimeEpisode(ctx context.Context, request api.GetAnimeEpisodeRequestObject) (api.GetAnimeEpisodeResponseObject, error) {
	episode, err := h.svc.GetEpisode(ctx, request.Id, request.Num)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetAnimeEpisode404JSONResponse{NotFoundJSONResponse: notFound("anime 集未找到")}, nil
		}
		return nil, err
	}
	return api.GetAnimeEpisode200JSONResponse(toEpisodeDTO(episode)), nil
}

// IncrementAnimeView POST /api/anime/{id}/view — 观看数 +1。
func (h *Handler) IncrementAnimeView(ctx context.Context, request api.IncrementAnimeViewRequestObject) (api.IncrementAnimeViewResponseObject, error) {
	if err := h.svc.IncrementView(ctx, request.Id); err != nil {
		return nil, err
	}
	return api.IncrementAnimeView204Response{}, nil
}

// ListAnimeUsedTags GET /api/anime/used-tags — anime 在用标签 (去重)。
// 网关编排: service 调 anime.ListUsedTagIDs 取在用 id → tag.ListByIDs 换名字。
func (h *Handler) ListAnimeUsedTags(ctx context.Context, request api.ListAnimeUsedTagsRequestObject) (api.ListAnimeUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListAnimeUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

// notFound 构造 404 响应体 (code=not_found + 中文 message)。
func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}
