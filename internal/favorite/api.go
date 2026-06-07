package favorite

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass-v3/gen/favorite/v1"
	"github.com/bukahou/geass-v3/gen/favorite/v1/favoritev1connect"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名。
const MetadataKeyUserID = "x-user-id"

// API 是 FavoriteService 的 gRPC handler 层。
//
// 错误映射约定:
//   - service.ErrAlreadyFavorited → CodeAlreadyExists (HTTP 409)
//   - service.ErrNotFavorited → CodeNotFound (HTTP 404)
//   - mediaType 不在白名单 → CodeInvalidArgument (HTTP 400)
//   - metadata 缺 user_id → CodeUnauthenticated (HTTP 401)
//   - DB 错误 → CodeInternal (HTTP 500)
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: API 必须实现完整 FavoriteServiceHandler 契约。
var _ favoritev1connect.FavoriteServiceHandler = (*API)(nil)

// ============ Handler ============

func (a *API) List(ctx context.Context, req *connect.Request[favoritev1.ListRequest]) (*connect.Response[favoritev1.ListResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	// List 允许 mediaType 留空, 非空必须在白名单
	if mediaType != "" && !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	page, err := a.svc.List(ctx, userID, mediaType, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&favoritev1.ListResponse{Page: pageToProto(page)})
	return resp, nil
}

func (a *API) Add(ctx context.Context, req *connect.Request[favoritev1.AddRequest]) (*connect.Response[favoritev1.AddResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	result, err := a.svc.Add(ctx, userID, mediaType, req.Msg.GetMediaId())
	if errors.Is(err, ErrAlreadyFavorited) {
		return nil, connect.NewError(connect.CodeAlreadyExists, err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&favoritev1.AddResponse{Status: statusToProto(result)})
	return resp, nil
}

func (a *API) Remove(ctx context.Context, req *connect.Request[favoritev1.RemoveRequest]) (*connect.Response[favoritev1.RemoveResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	result, err := a.svc.Remove(ctx, userID, mediaType, req.Msg.GetMediaId())
	if errors.Is(err, ErrNotFavorited) {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&favoritev1.RemoveResponse{Status: statusToProto(result)})
	return resp, nil
}

func (a *API) Toggle(ctx context.Context, req *connect.Request[favoritev1.ToggleRequest]) (*connect.Response[favoritev1.ToggleResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	result, err := a.svc.Toggle(ctx, userID, mediaType, req.Msg.GetMediaId())
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&favoritev1.ToggleResponse{Status: statusToProto(result)})
	return resp, nil
}

func (a *API) Check(ctx context.Context, req *connect.Request[favoritev1.CheckRequest]) (*connect.Response[favoritev1.CheckResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	result, err := a.svc.Check(ctx, userID, mediaType, req.Msg.GetMediaId())
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&favoritev1.CheckResponse{Status: statusToProto(result)})
	return resp, nil
}

func (a *API) BatchCheck(ctx context.Context, req *connect.Request[favoritev1.BatchCheckRequest]) (*connect.Response[favoritev1.BatchCheckResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	favoritedIDs, err := a.svc.BatchCheck(ctx, userID, mediaType, req.Msg.GetMediaIds())
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&favoritev1.BatchCheckResponse{FavoritedIds: favoritedIDs})
	return resp, nil
}

// ============ Metadata 提取 ============

func extractUserID(req connect.AnyRequest) (int64, error) {
	raw := req.Header().Get(MetadataKeyUserID)
	if raw == "" {
		return 0, connect.NewError(connect.CodeUnauthenticated, errors.New("缺少 "+MetadataKeyUserID+" header (gateway 应注入)"))
	}

	userID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, connect.NewError(connect.CodeUnauthenticated, fmt.Errorf("%s 不是合法整数: %s", MetadataKeyUserID, raw))
	}
	if userID <= 0 {
		return 0, connect.NewError(connect.CodeUnauthenticated, fmt.Errorf("%s 必须为正整数, 实际: %d", MetadataKeyUserID, userID))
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
