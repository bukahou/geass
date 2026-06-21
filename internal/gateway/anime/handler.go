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
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// errMissingBody: POST 端点缺请求体 (映射 400)。
var errMissingBody = errors.New("缺少请求体")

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

// ===== 重构端点 (全 POST + body, 单一职责) =====

// QueryAnime POST /api/anime/query — 可组合筛选统一入口。
func (h *Handler) QueryAnime(ctx context.Context, request api.QueryAnimeRequestObject) (api.QueryAnimeResponseObject, error) {
	page, err := h.svc.Query(ctx, request.Body)
	if err != nil {
		return nil, err
	}
	return api.QueryAnime200JSONResponse(toAnimePageDTO(page)), nil
}

// QueryAnimeUsedTags POST /api/anime/used-tags — 在用标签 (POST 版)。
func (h *Handler) QueryAnimeUsedTags(ctx context.Context, request api.QueryAnimeUsedTagsRequestObject) (api.QueryAnimeUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAnimeUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

// QueryAnimeUsedTypes / Studios / Seasons / Years POST /api/anime/used-X — 筛选下拉源。
func (h *Handler) QueryAnimeUsedTypes(ctx context.Context, request api.QueryAnimeUsedTypesRequestObject) (api.QueryAnimeUsedTypesResponseObject, error) {
	out, err := h.svc.ListUsedTypes(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAnimeUsedTypes200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) QueryAnimeUsedStudios(ctx context.Context, request api.QueryAnimeUsedStudiosRequestObject) (api.QueryAnimeUsedStudiosResponseObject, error) {
	out, err := h.svc.ListUsedStudios(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAnimeUsedStudios200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) QueryAnimeUsedSeasons(ctx context.Context, request api.QueryAnimeUsedSeasonsRequestObject) (api.QueryAnimeUsedSeasonsResponseObject, error) {
	out, err := h.svc.ListUsedSeasons(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAnimeUsedSeasons200JSONResponse(nonNilStrs(out)), nil
}

func (h *Handler) QueryAnimeUsedYears(ctx context.Context, request api.QueryAnimeUsedYearsRequestObject) (api.QueryAnimeUsedYearsResponseObject, error) {
	out, err := h.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, err
	}
	return api.QueryAnimeUsedYears200JSONResponse(nonNilStrs(out)), nil
}

// GetAnimeDetailPost POST /api/anime/detail — 详情 (POST body 版)。
func (h *Handler) GetAnimeDetailPost(ctx context.Context, request api.GetAnimeDetailPostRequestObject) (api.GetAnimeDetailPostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	detail, err := h.svc.GetDetail(ctx, request.Body.Id)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return api.GetAnimeDetailPost404JSONResponse{NotFoundJSONResponse: notFound("anime 未找到")}, nil
		}
		return nil, err
	}
	return api.GetAnimeDetailPost200JSONResponse(toAnimeDetailDTO(detail)), nil
}

// ViewAnimePost POST /api/anime/view — 观看数 +1 (POST body 版)。
func (h *Handler) ViewAnimePost(ctx context.Context, request api.ViewAnimePostRequestObject) (api.ViewAnimePostResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingBody)
	}
	if err := h.svc.IncrementView(ctx, request.Body.Id); err != nil {
		return nil, err
	}
	return api.ViewAnimePost204Response{}, nil
}

// notFound 构造 404 响应体 (code=not_found + 中文 message)。
func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Code: "not_found", Message: msg}
}

// nonNilStrs 保证返回非 nil slice (JSON 出 [] 而非 null)。
func nonNilStrs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
