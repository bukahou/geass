package history

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"github.com/bukahou/geass-v3/pkg/binuuid"

	historyv1 "github.com/bukahou/geass-v3/gen/history/v1"
	"github.com/bukahou/geass-v3/gen/history/v1/historyv1connect"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名。
// 跟 CLAUDE.md "x-user-id" 约定一致, Connect-RPC 走 HTTP header 透传。
const MetadataKeyUserID = "x-user-id"

// API 是 HistoryService 的 gRPC handler 层 (实现 historyv1connect.HistoryServiceHandler)。
//
// 关键设计:
//   - user_id 从 metadata (HTTP header `x-user-id`) 取, 不在请求体
//   - 所有 mediaType (除 List 留空) 必须在白名单 (anime / av / ura_anime / drama)
//   - service.ErrHistoryNotFound → connect.CodeNotFound
//   - DB 错误 → connect.CodeInternal
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: API 必须实现完整 HistoryServiceHandler 契约。
var _ historyv1connect.HistoryServiceHandler = (*API)(nil)

// ============ Handler ============

func (a *API) List(ctx context.Context, req *connect.Request[historyv1.ListRequest]) (*connect.Response[historyv1.ListResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	// List 允许 mediaType 留空 (全部), 非空必须在白名单
	if mediaType != "" && !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	page, err := a.svc.List(ctx, userID, mediaType, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&historyv1.ListResponse{Page: pageToProto(page)})
	return resp, nil
}

func (a *API) GetProgress(ctx context.Context, req *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	view, err := a.svc.GetProgress(ctx, userID, mediaType, req.Msg.GetMediaId())
	if err != nil {
		return nil, internalErr(err)
	}
	if view == nil {
		return nil, notFound("history")
	}

	resp := connect.NewResponse(&historyv1.GetProgressResponse{Item: historyViewToProto(view)})
	return resp, nil
}

func (a *API) GetAnimeEpisodeProgress(ctx context.Context, req *connect.Request[historyv1.GetAnimeEpisodeProgressRequest]) (*connect.Response[historyv1.GetAnimeEpisodeProgressResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	view, err := a.svc.GetAnimeEpisodeProgress(ctx, userID, req.Msg.GetAnimeId(), req.Msg.GetEpisode())
	if err != nil {
		return nil, internalErr(err)
	}
	if view == nil {
		return nil, notFound("history")
	}

	resp := connect.NewResponse(&historyv1.GetAnimeEpisodeProgressResponse{Item: historyViewToProto(view)})
	return resp, nil
}

func (a *API) RecordPlay(ctx context.Context, req *connect.Request[historyv1.RecordPlayRequest]) (*connect.Response[historyv1.RecordPlayResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	if err := a.svc.RecordPlay(ctx, userID, mediaType, req.Msg.GetMediaId(), req.Msg.GetEpisode()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&historyv1.RecordPlayResponse{}), nil
}

func (a *API) UpdateProgress(ctx context.Context, req *connect.Request[historyv1.UpdateProgressRequest]) (*connect.Response[historyv1.UpdateProgressResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	result, err := a.svc.UpdateProgress(ctx, userID, mediaType, req.Msg.GetMediaId(), req.Msg.GetEpisode(),
		req.Msg.GetWatchDuration(), req.Msg.GetTotalDuration())
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&historyv1.UpdateProgressResponse{
		ProgressPercent: result.ProgressPercent,
		IsCompleted:     result.IsCompleted,
	})
	return resp, nil
}

// 注: Delete / Clear 暂不开放, proto 不暴露这两个 RPC

// ============ Metadata 提取 ============

// extractUserID 从 Connect 请求 header 取 x-user-id。
// gateway middleware 解析 JWT 后注入此 header, history service trust 该值。
func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	raw := req.Header().Get(MetadataKeyUserID)
	if raw == "" {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New("缺少 "+MetadataKeyUserID+" header (gateway 应注入)"))
	}

	// ⚠️ 值是 UUID 的【字符串形式】—— 存储层用 BINARY(16) 是存储层的决定,
	// 不外泄到服务间契约 (见 cross-exam D2 裁决)。
	userID, err := binuuid.Parse(raw)
	if err != nil {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			fmt.Errorf("%s 不是合法 UUID: %s", MetadataKeyUserID, raw))
	}
	// ⛔ 零值 UUID 不属于任何人 —— 与 binuuid.Value 拒绝写入零值同一条理由。
	if userID.IsZero() {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New(MetadataKeyUserID+" 是零值 UUID"))
	}
	return userID, nil
}

// ============ 错误辅助 ============

func internalErr(err error) error {
	return connect.NewError(connect.CodeInternal, err)
}

func invalidArg(err error) error {
	return connect.NewError(connect.CodeInvalidArgument, err)
}

func notFound(resource string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(resource+" 未找到"))
}
