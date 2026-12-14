package favorite

import (
	"context"
	"errors"
	"fmt"

	"github.com/bukahou/geass/pkg/identity"
	"github.com/bukahou/geass/pkg/rpcerror"
	"github.com/bukahou/geass/pkg/typefilter"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/pkg/binuuid"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名。
const MetadataKeyUserID = identity.HeaderUserID

// API 是 FavoriteService 的 gRPC handler 层。
//
// Add / Remove 幂等: 已收藏 / 本来没收藏时同样成功, 响应的 already_favorited / not_favorited 说明这次没有改动。
//
// 错误映射约定:
//   - mediaType 不在白名单 → CodeInvalidArgument (HTTP 400)
//   - metadata 缺 user_id → CodeUnauthenticated (HTTP 401)
//   - DB 错误 → CodeInternal (HTTP 500; 请求已取消 / 超时另分, 见 pkg/rpcerror)
type API struct {
	svc     Service
	ratings RatingService
}

// NewAPI 构造 FavoriteService handler: svc 管收藏, ratings 管评分 (两张表, 同一个服务)。
func NewAPI(svc Service, ratings RatingService) *API {
	return &API{svc: svc, ratings: ratings}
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
		return nil, internalErr(ctx, err)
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
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&favoritev1.AddResponse{Status: statusToProto(result), AlreadyFavorited: result.Unchanged})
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
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&favoritev1.RemoveResponse{Status: statusToProto(result), NotFavorited: result.Unchanged})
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
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&favoritev1.ToggleResponse{Status: statusToProto(result)})
	return resp, nil
}

func (a *API) Check(ctx context.Context, req *connect.Request[favoritev1.CheckRequest]) (*connect.Response[favoritev1.CheckResponse], error) {
	anonymous := !identity.HasUser(req.Header())
	var userID binuuid.ID
	if !anonymous {
		id, err := extractUserID(req)
		if err != nil {
			return nil, err
		}
		userID = id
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

	// 访客: 只回答「能不能收藏」(与人无关), ⛔ 不查库; status 缺失
	if anonymous {
		return connect.NewResponse(&favoritev1.CheckResponse{Favoritable: true}), nil
	}

	result, err := a.svc.Check(ctx, userID, mediaType, req.Msg.GetMediaId())
	if err != nil {
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&favoritev1.BatchCheckResponse{FavoritedIds: favoritedIDs})
	return resp, nil
}

// ============ Metadata 提取 ============

// extractUserID 取网关注入的调用者 id (解析规则见 pkg/identity)。
func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	return identity.UserIDFromHeader(req.Header())
}

// ============ 错误辅助 ============

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}

// errMediaIDRequired 写入口的作品 id 缺失 (落成 0) 或为负 —— ⛔ 不按零值写进库。
var errMediaIDRequired = errors.New("mediaId 必须为正整数")

func invalidArg(err error) error {
	return connect.NewError(connect.CodeInvalidArgument, err)
}
