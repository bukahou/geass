package favorite

import (
	"context"
	"errors"
	"fmt"
	"github.com/bukahou/geass/pkg/typefilter"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/pkg/binuuid"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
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

	// ⭐ 单个类型 (点名查一类) 或类型集合 (网关按领域传), 归一规则见 pkg/typefilter
	filter, err := typefilter.Resolve(req.Msg.GetMediaType(), req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, invalidArg(fmt.Errorf("%w: %q", err, req.Msg.GetMediaType()))
	}
	if filter.Empty {
		// 给了类型集合但本服务一类都不存 ⇒ 空页, ⛔ 不退化成"全部"
		return connect.NewResponse(&favoritev1.ListResponse{Page: pageToProto(&Page{Items: nil, Page: int(req.Msg.GetPage()), PageSize: int(req.Msg.GetPageSize())})}), nil
	}

	page, err := a.svc.List(ctx, userID, filter.Types, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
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
	if req.Msg.GetMediaId() <= 0 {
		return nil, invalidArg(errMediaIDRequired)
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
	if req.Msg.GetMediaId() <= 0 {
		return nil, invalidArg(errMediaIDRequired)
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

	// ⭐ 白名单外的类型 = 不可收藏, 照实回答而【不报错】—— 作品页靠 favoritable 决定显不显示按钮
	// (见 proto 的 CheckResponse.favoritable)。⛔ 不查库: 不可能有这类收藏。
	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return connect.NewResponse(&favoritev1.CheckResponse{
			Status:      &favoritev1.FavoriteStatus{IsFavorited: false},
			Favoritable: false,
		}), nil
	}

	result, err := a.svc.Check(ctx, userID, mediaType, req.Msg.GetMediaId())
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&favoritev1.CheckResponse{Status: statusToProto(result), Favoritable: true})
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

// errMediaIDRequired 写入口的作品 id 缺失 (落成 0) 或为负 —— ⛔ 不按零值写进库。
var errMediaIDRequired = errors.New("mediaId 必须为正整数")

func invalidArg(err error) error {
	return connect.NewError(connect.CodeInvalidArgument, err)
}
