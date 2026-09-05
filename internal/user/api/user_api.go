package api

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"github.com/bukahou/geass-v3/pkg/binuuid"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/gen/user/v1/userv1connect"
	"github.com/bukahou/geass-v3/internal/user/password"
	"github.com/bukahou/geass-v3/internal/user/service"
)

// UserAPI 实现 user.v1.UserServiceHandler (17 RPC)。
type UserAPI struct {
	svc service.UserService
}

func NewUserAPI(svc service.UserService) *UserAPI {
	return &UserAPI{svc: svc}
}

var _ userv1connect.UserServiceHandler = (*UserAPI)(nil)

// ============ 基础信息 ============

func (a *UserAPI) GetInfo(ctx context.Context, req *connect.Request[userv1.GetInfoRequest]) (*connect.Response[userv1.GetInfoResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	user, err := a.svc.GetInfo(ctx, userID)
	if errors.Is(err, service.ErrUserNotFound) {
		return nil, notFound(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	// ⚠️ 权限单独查一次 —— 它不在 users 表里, 而 userToProto 的签名
	// 强制这里必须显式提供 (忘了就编译不过, 见 mapper 注释)。
	perms, err := a.svc.ListPermissions(ctx, userID)
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&userv1.GetInfoResponse{User: userToProto(user, perms)}), nil
}

func (a *UserAPI) Update(ctx context.Context, req *connect.Request[userv1.UpdateRequest]) (*connect.Response[userv1.UpdateResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	user, err := a.svc.Update(ctx, userID, req.Msg.GetName(), req.Msg.GetEmail())
	if errors.Is(err, service.ErrUserNotFound) {
		return nil, notFound(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	perms, err := a.svc.ListPermissions(ctx, userID)
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&userv1.UpdateResponse{User: userToProto(user, perms)}), nil
}

func (a *UserAPI) UpdatePassword(ctx context.Context, req *connect.Request[userv1.UpdatePasswordRequest]) (*connect.Response[userv1.UpdatePasswordResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	err = a.svc.UpdatePassword(ctx, userID, req.Msg.GetOldPassword(), req.Msg.GetNewPassword())
	if errors.Is(err, service.ErrUserNotFound) {
		return nil, notFound(err)
	}
	if errors.Is(err, service.ErrInvalidCredentials) {
		return nil, unauthenticated(err)
	}
	// 第三方账号没有密码 —— 这是"请求本身无意义"而非"凭证不对", 用 400 而非 401
	if errors.Is(err, service.ErrPasswordOpOnFederated) {
		return nil, invalidArg(err)
	}
	// ⚠️ 长度上下限【两条都要映射】。只映射下限时, 超长口令会落进
	// 下面的 internalErr 兜底变成 5xx —— 而超长这条从公开的注册接口
	// 无需任何凭据即可触发, 且专门命中用长 passphrase 的人。
	if errors.Is(err, password.ErrTooShort) || errors.Is(err, password.ErrTooLong) {
		return nil, invalidArg(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.UpdatePasswordResponse{}), nil
}

// GetPermissions 供 gateway 门禁调用。
//
// ⚠️ 它【不做 admin 校验】—— 任何已认证的调用方都可以查【指定用户】的权限。
// 理由: 它的调用方是 gateway 门禁, 而门禁发生在鉴权之前, 此时还不知道
// 调用者是谁。这道 RPC 只在集群内可达 (无公网路由), 与 x-user-id 同一信任模型。
// ⛔ 若将来把它暴露到公网, 必须先加调用方校验。
func (a *UserAPI) GetPermissions(ctx context.Context, req *connect.Request[userv1.GetPermissionsRequest]) (*connect.Response[userv1.GetPermissionsResponse], error) {
	userID, err := binuuid.Parse(req.Msg.GetUserId())
	if err != nil {
		return nil, invalidArg(fmt.Errorf("user_id 不是合法 UUID: %s", req.Msg.GetUserId()))
	}
	perms, active, err := a.svc.AuthContext(ctx, userID)
	if err != nil {
		return nil, internalErr(err)
	}
	// ⭐ 空集是正常返回, ⛔ 不是 NotFound。
	return connect.NewResponse(&userv1.GetPermissionsResponse{
		Permissions: perms,
		// ⭐ 顺路带回账号状态 —— 让封禁在受限前缀上【立即生效】, 零额外查询。
		Active: active,
	}), nil
}

func (a *UserAPI) GrantPermission(ctx context.Context, req *connect.Request[userv1.GrantPermissionRequest]) (*connect.Response[userv1.GrantPermissionResponse], error) {
	callerID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	targetID, err := binuuid.Parse(req.Msg.GetTargetUserId())
	if err != nil {
		return nil, invalidArg(fmt.Errorf("target_user_id 不是合法 UUID"))
	}

	err = a.svc.GrantPermission(ctx, callerID, targetID, req.Msg.GetPermission())
	switch {
	case errors.Is(err, service.ErrNotAdmin):
		return nil, permissionDenied(err)
	case errors.Is(err, service.ErrInvalidPermission):
		return nil, invalidArg(err)
	case errors.Is(err, service.ErrUserNotFound):
		return nil, notFound(err)
	case err != nil:
		return nil, internalErr(err)
	}
	return connect.NewResponse(&userv1.GrantPermissionResponse{}), nil
}

func (a *UserAPI) RevokePermission(ctx context.Context, req *connect.Request[userv1.RevokePermissionRequest]) (*connect.Response[userv1.RevokePermissionResponse], error) {
	callerID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	targetID, err := binuuid.Parse(req.Msg.GetTargetUserId())
	if err != nil {
		return nil, invalidArg(fmt.Errorf("target_user_id 不是合法 UUID"))
	}

	err = a.svc.RevokePermission(ctx, callerID, targetID, req.Msg.GetPermission())
	switch {
	case errors.Is(err, service.ErrNotAdmin):
		return nil, permissionDenied(err)
	case err != nil:
		return nil, internalErr(err)
	}
	return connect.NewResponse(&userv1.RevokePermissionResponse{}), nil
}

// ============ Session ============

func (a *UserAPI) ListSessions(ctx context.Context, req *connect.Request[userv1.ListSessionsRequest]) (*connect.Response[userv1.ListSessionsResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	items, err := a.svc.ListSessions(ctx, userID)
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.ListSessionsResponse{
		Items: sessionsToProto(items, extractSessionID(req)),
	}), nil
}

func (a *UserAPI) RevokeSession(ctx context.Context, req *connect.Request[userv1.RevokeSessionRequest]) (*connect.Response[userv1.RevokeSessionResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	err = a.svc.RevokeSession(ctx, userID, req.Msg.GetSessionId())
	if errors.Is(err, service.ErrInvalidRefreshToken) {
		return nil, notFound(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.RevokeSessionResponse{}), nil
}

func (a *UserAPI) RevokeAllSessions(ctx context.Context, req *connect.Request[userv1.RevokeAllSessionsRequest]) (*connect.Response[userv1.RevokeAllSessionsResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	n, err := a.svc.RevokeOtherSessions(ctx, userID, extractSessionID(req))
	if errors.Is(err, service.ErrNoCurrentSession) {
		// ⚠️ 判不出当前会话时【拒绝】而不是全部登出 ——
		// 后者会把用户自己也踢掉, 那是他按这个按钮时最不希望发生的事。
		return nil, invalidArg(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.RevokeAllSessionsResponse{Revoked: int32(n)}), nil
}

// ============ 偏好 ============

func (a *UserAPI) GetSettings(ctx context.Context, req *connect.Request[userv1.GetSettingsRequest]) (*connect.Response[userv1.GetSettingsResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	s, err := a.svc.GetSettings(ctx, userID)
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.GetSettingsResponse{Settings: settingToProto(s)}), nil
}

func (a *UserAPI) UpdateSettings(ctx context.Context, req *connect.Request[userv1.UpdateSettingsRequest]) (*connect.Response[userv1.UpdateSettingsResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	in := settingFromProto(req.Msg.GetSettings())
	if in == nil {
		return nil, invalidArg(errors.New("settings 不能为空"))
	}

	out, err := a.svc.UpdateSettings(ctx, userID, in)
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.UpdateSettingsResponse{Settings: settingToProto(out)}), nil
}

// ============ 统计 & 审计 ============

func (a *UserAPI) GetStats(ctx context.Context, req *connect.Request[userv1.GetStatsRequest]) (*connect.Response[userv1.GetStatsResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	s, err := a.svc.GetStats(ctx, userID)
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.GetStatsResponse{Stats: statsToProto(s)}), nil
}

func (a *UserAPI) ListLoginHistory(ctx context.Context, req *connect.Request[userv1.ListLoginHistoryRequest]) (*connect.Response[userv1.ListLoginHistoryResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	page, err := a.svc.ListLoginHistory(ctx, userID, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&userv1.ListLoginHistoryResponse{
		Page: &userv1.LoginPage{
			Items:    loginRecordsToProto(page.Items),
			Total:    page.Total,
			Page:     int32(page.Page),
			PageSize: int32(page.PageSize),
		},
	})
	return resp, nil
}

// ============ 邮箱验证 ============

func (a *UserAPI) SendVerifyEmail(ctx context.Context, req *connect.Request[userv1.SendVerifyEmailRequest]) (*connect.Response[userv1.SendVerifyEmailResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	err = a.svc.SendVerifyEmail(ctx, userID)
	if errors.Is(err, service.ErrUserNotFound) {
		return nil, notFound(err)
	}
	if errors.Is(err, service.ErrEmailNotSet) {
		return nil, invalidArg(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.SendVerifyEmailResponse{}), nil
}

func (a *UserAPI) VerifyEmail(ctx context.Context, req *connect.Request[userv1.VerifyEmailRequest]) (*connect.Response[userv1.VerifyEmailResponse], error) {
	// 注: VerifyEmail 不需要 metadata (用户可能未登录就点击邮件链接)
	err := a.svc.VerifyEmail(ctx, req.Msg.GetToken())
	if errors.Is(err, service.ErrInvalidToken) {
		return nil, invalidArg(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.VerifyEmailResponse{}), nil
}

// ============ 找回密码 ============

func (a *UserAPI) ForgotPassword(ctx context.Context, req *connect.Request[userv1.ForgotPasswordRequest]) (*connect.Response[userv1.ForgotPasswordResponse], error) {
	// 未登录, 不需 metadata
	if err := a.svc.ForgotPassword(ctx, req.Msg.GetEmail()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&userv1.ForgotPasswordResponse{}), nil
}

func (a *UserAPI) ResetPassword(ctx context.Context, req *connect.Request[userv1.ResetPasswordRequest]) (*connect.Response[userv1.ResetPasswordResponse], error) {
	// 未登录, 不需 metadata
	err := a.svc.ResetPassword(ctx, req.Msg.GetEmail(), req.Msg.GetCode(), req.Msg.GetNewPassword())
	if errors.Is(err, service.ErrInvalidCode) {
		return nil, invalidArg(err)
	}
	if errors.Is(err, service.ErrPasswordOpOnFederated) {
		return nil, invalidArg(err)
	}
	// ⚠️ 长度上下限【两条都要映射】。只映射下限时, 超长口令会落进
	// 下面的 internalErr 兜底变成 5xx —— 而超长这条从公开的注册接口
	// 无需任何凭据即可触发, 且专门命中用长 passphrase 的人。
	if errors.Is(err, password.ErrTooShort) || errors.Is(err, password.ErrTooLong) {
		return nil, invalidArg(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.ResetPasswordResponse{}), nil
}

// ============ admin ============

func (a *UserAPI) ListUsers(ctx context.Context, req *connect.Request[userv1.ListUsersRequest]) (*connect.Response[userv1.ListUsersResponse], error) {
	callerID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	page, err := a.svc.ListUsers(ctx, callerID, int(req.Msg.GetPage()), int(req.Msg.GetPageSize()), req.Msg.GetStatusFilter())
	if errors.Is(err, service.ErrNotAdmin) {
		return nil, permissionDenied(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	// ⚠️ 批量取权限而不是逐个查 —— N+1 在当前用户量下看不出来,
	// 但它是那种"数据长起来才暴露、而那时改起来最贵"的问题。
	ids := make([]binuuid.ID, 0, len(page.Items))
	for _, u := range page.Items {
		ids = append(ids, u.ID)
	}
	permsOf, err := a.svc.ListPermissionsBatch(ctx, ids)
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&userv1.ListUsersResponse{
		Page: &userv1.UserPage{
			Items:    usersToProto(page.Items, permsOf),
			Total:    page.Total,
			Page:     int32(page.Page),
			PageSize: int32(page.PageSize),
		},
	})
	return resp, nil
}

func (a *UserAPI) BanUser(ctx context.Context, req *connect.Request[userv1.BanUserRequest]) (*connect.Response[userv1.BanUserResponse], error) {
	callerID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	targetID, err := binuuid.Parse(req.Msg.GetTargetUserId())
	if err != nil {
		return nil, invalidArg(fmt.Errorf("target_user_id 不是合法 UUID"))
	}

	err = a.svc.BanUser(ctx, callerID, targetID, req.Msg.GetStatus())
	if errors.Is(err, service.ErrNotAdmin) {
		return nil, permissionDenied(err)
	}
	if errors.Is(err, service.ErrInvalidStatus) {
		return nil, invalidArg(err)
	}
	if errors.Is(err, service.ErrUserNotFound) {
		return nil, notFound(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	return connect.NewResponse(&userv1.BanUserResponse{}), nil
}
