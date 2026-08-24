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

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// errMissingBody: POST 端点缺请求体 (映射 400)。
var errMissingBody = errors.New("缺少请求体")

// Handler 实现 StrictServerInterface 的 anime 子集。
// 通过 Go struct embedding 组合进 gateway 的总 Server (见 server.go)。
type Handler struct {
	svc *Service
}

// NewHandler 构造 anime BFF handler。
func NewHandler(media *client.MediaClients) *Handler {
	return &Handler{
		svc: NewService(media),
	}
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
