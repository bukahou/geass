// Package admin 实现 API v2 的管理端点: 用户列表与授权、封禁 (handler.go, 下游 user 服务; iOS 也在用),
// 与主站后台的各页 (report_handler.go 总览 / 观看, works_handler.go 作品 / 标签, work_edit_handler.go 改资料, quality_handler.go 画质,
// ops_handler.go 运维, 下游 admin 服务; account_handler.go 用户 / 登录记录, 下游 user 与 admin 服务)。
//
// ⭐ 人员管理做 v2 原生端点, ⛔ 不把 v1 的 /api/admin/users* 镜像进 v2 契约
// (v1 已冻结、预定下线; 镜像等于让 v2 认领一批要删的端点)。
//
// ⚠️ 本包【不做】权限判断: 网关门禁 (RESTAdminPrefixes 含 /api/v2/admin) 先拦,
// 下游 user / admin 服务每个 RPC 再 requireAdmin 兜底。调用者身份经 client.NewMediaRequest
// 透传的 metadata 交给下游。⛔ 这里再判一次只会多出一个可能与下游不一致的地方。
//
// ⭐ 哪个账号的哪一项不能改 (自己的 / 持 * 的 / 管理员不能直接封) 由 user 服务判断并拦住, 这里只把原因翻成错误码 (toProtected)。
package admin

import (
	"context"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/bukahou/geass/gen/admin/v1/adminv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// Handler 实现 v2 StrictServerInterface 的管理端点。
// ⭐ 依赖 Connect 生成的【接口】, 单测塞假实现, ⛔ 不必起下游服务。
type Handler struct {
	user   userv1connect.UserServiceClient
	report adminv1connect.AdminServiceClient
}

// NewHandler 构造管理端点 handler。user = 人员管理的下游, report = 后台各页的下游。
func NewHandler(user userv1connect.UserServiceClient, report adminv1connect.AdminServiceClient) *Handler {
	return &Handler{user: user, report: report}
}

// ListAdminUsers GET /api/v2/admin/users —— 用户列表。
//
// ⚠️ 下游是 page/page_size: 与 browse 同样把 offset 包进不透明游标 (shared.PageParams)。
// 下一页按 total 判断而不是"本页拿满": 恰好整页时 NextCursor 会多给一个指向空页的游标。
func (h *Handler) ListAdminUsers(ctx context.Context, req api.ListAdminUsersRequestObject) (api.ListAdminUsersResponseObject, error) {
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	status := ""
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	resp, err := h.user.ListUsers(ctx, client.NewMediaRequest(ctx, &userv1.ListUsersRequest{
		Page: page, PageSize: size, StatusFilter: status,
	}))
	if err != nil {
		return nil, err
	}
	p := resp.Msg.GetPage()
	out := api.AdminUserPage{Items: make([]api.AdminUser, 0, len(p.GetItems())), Total: p.GetTotal()}
	for _, u := range p.GetItems() {
		out.Items = append(out.Items, toAdminUser(u))
	}
	if next := int64(page-1)*int64(size) + int64(len(p.GetItems())); len(p.GetItems()) > 0 && next < p.GetTotal() {
		c := shared.EncodeOffsetCursor(int(next))
		out.NextCursor = &c
	}
	return api.ListAdminUsers200JSONResponse(out), nil
}

// GrantUserPermission PUT /api/v2/admin/users/{userId}/permissions/{permission} —— 授予 (幂等)。
func (h *Handler) GrantUserPermission(ctx context.Context, req api.GrantUserPermissionRequestObject) (api.GrantUserPermissionResponseObject, error) {
	_, err := h.user.GrantPermission(ctx, client.NewMediaRequest(ctx, &userv1.GrantPermissionRequest{
		TargetUserId: req.UserId.String(), Permission: req.Permission,
	}))
	if protected := toProtected(err); protected != nil {
		return api.GrantUserPermissiondefaultJSONResponse{Body: *protected, StatusCode: protectedStatusCode}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GrantUserPermission204Response{}, nil
}

// RevokeUserPermission DELETE /api/v2/admin/users/{userId}/permissions/{permission} —— 撤销 (幂等)。
func (h *Handler) RevokeUserPermission(ctx context.Context, req api.RevokeUserPermissionRequestObject) (api.RevokeUserPermissionResponseObject, error) {
	_, err := h.user.RevokePermission(ctx, client.NewMediaRequest(ctx, &userv1.RevokePermissionRequest{
		TargetUserId: req.UserId.String(), Permission: req.Permission,
	}))
	if protected := toProtected(err); protected != nil {
		return api.RevokeUserPermissiondefaultJSONResponse{Body: *protected, StatusCode: protectedStatusCode}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.RevokeUserPermission204Response{}, nil
}

// UpdateUserStatus PUT /api/v2/admin/users/{userId}/status —— 封禁 / 解封。
// ⭐ 不能登录的状态下游会同步吊销会话并推进吊销纪元 (见契约)。
func (h *Handler) UpdateUserStatus(ctx context.Context, req api.UpdateUserStatusRequestObject) (api.UpdateUserStatusResponseObject, error) {
	_, err := h.user.BanUser(ctx, client.NewMediaRequest(ctx, &userv1.BanUserRequest{
		TargetUserId: req.UserId.String(), Status: string(req.Body.Status),
	}))
	if protected := toProtected(err); protected != nil {
		return api.UpdateUserStatusdefaultJSONResponse{Body: *protected, StatusCode: protectedStatusCode}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.UpdateUserStatus204Response{}, nil
}

// toAdminUser 下游 User → v2 AdminUser。
//
// ⚠️ 与 v1 admin 包的 toAdminUserDTO 同规则, 但目标类型不同 (两份契约各生成一份),
// ⛔ 不让 v2 import v1 的包: v1 已冻结, 依赖它等于把冻结的东西拖回活跃路径。
func toAdminUser(u *userv1.User) api.AdminUser {
	return api.AdminUser{
		Id:       parseUUID(u.GetId()),
		Username: u.GetUsername(),
		// ⚠️ protojson 省略空 repeated ⇒ nil ⇒ JSON null; 契约 required, 且 [] 与 null 语义不同
		Permissions:   emptyIfNil(u.GetPermissions()),
		Status:        api.UserStatus(u.GetStatus()),
		AuthType:      authType(u.GetAuthType()),
		Name:          shared.OptStr(u.GetName()),
		Email:         shared.OptStr(u.GetEmail()),
		AvatarUrl:     shared.OptStr(u.GetAvatarUrl()),
		LastLoginAt:   timePtr(u.GetLastLoginAt()),
		LoginCount:    ptr(u.GetLoginCount()),
		EmailVerified: ptr(u.GetEmailVerified()),
		CreatedAt:     timePtr(u.GetCreatedAt()),
	}
}

// authType 空值当作 password: 存量账号建于 auth_type 列之前 —— "本地密码账号"是唯一安全的假设
// (它不会让客户端误以为某个账号没有密码)。
func authType(v string) api.AuthType {
	if v == string(api.AuthTypeFederated) {
		return api.AuthTypeFederated
	}
	return api.AuthTypePassword
}

func ptr[T any](v T) *T { return &v }

func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

// parseUUID 展示用映射: 解析失败给零值, ⛔ 不让一个畸形 id 拖垮整页列表 (不做认证决策)。
func parseUUID(s string) openapi_types.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		return openapi_types.UUID{}
	}
	return id
}

func emptyIfNil(perms []string) []string {
	if perms == nil {
		return []string{}
	}
	return perms
}
