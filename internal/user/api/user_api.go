package api

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/user/service"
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
		return nil, internalErr(ctx, err)
	}

	// ⚠️ 权限单独查一次 —— 它不在 users 表里, 而 userToProto 的签名
	// 强制这里必须显式提供 (忘了就编译不过, 见 mapper 注释)。
	perms, err := a.svc.ListPermissions(ctx, userID)
	if err != nil {
		return nil, internalErr(ctx, err)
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
	// ⭐ failed_precondition 是一个前端能识别的独立码 —— 它要据此把用户
	// 引到改邮箱流程, 而不是笼统地显示"参数错误"。
	if errors.Is(err, service.ErrEmailChangeRequiresVerification) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	}
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	perms, err := a.svc.ListPermissions(ctx, userID)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&userv1.UpdateResponse{User: userToProto(user, perms)}), nil
}

// UpdatePassword 改口令 (⑤) 或首次设密 (⑥)。
//
// ⚠️ 响应体【必须】带回两样东西, 丢掉任何一样都会造成一个安静的故障:
//
//	① 泄露警告 —— geass 采用警告放行, 丢了等于这个检查根本不存在
//	② 重签的新 token —— 改密吊销全部会话(含当前), 丢了用户下一次请求就掉线
func (a *UserAPI) UpdatePassword(ctx context.Context, req *connect.Request[userv1.UpdatePasswordRequest]) (*connect.Response[userv1.UpdatePasswordResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	out, err := a.svc.UpdatePassword(ctx, service.PasswordChangeInput{
		UserID:      userID,
		OldPassword: req.Msg.GetOldPassword(),
		NewPassword: req.Msg.GetNewPassword(),
		// ⭐ sid 来自 access token, 由 gateway 注入 —— 用于改密后重签当前设备。
		CurrentSessionID: extractSessionID(req),
		UserAgent:        req.Msg.GetUserAgent(),
		ClientIP:         req.Msg.GetClientIp(),
	})
	if err != nil {
		return nil, mapPasswordError(ctx, err)
	}

	resp := &userv1.UpdatePasswordResponse{
		PasswordBreached: out.Advice.Breached,
		BreachCount:      int64(out.Advice.BreachCount),
		BreachChecked:    out.Advice.Checked,
		RevokedSessions:  int32(out.RevokedCount),
	}
	// ⚠️ 重签可能没发生(没传 sid, 或签发失败) —— 此时这几个字段留空,
	// 前端据此提示"请重新登录"。⛔ 不要伪造一个空 token 让前端以为拿到了。
	if out.NewRefreshToken != "" {
		resp.RefreshToken = out.NewRefreshToken
		resp.AccessToken = out.NewAccessToken
		if !out.NewSession.ExpiresAt.IsZero() {
			resp.RefreshExpiresAt = timestamppb.New(out.NewSession.ExpiresAt)
		}
		if !out.NewAccessExpiresAt.IsZero() {
			resp.AccessExpiresAt = timestamppb.New(out.NewAccessExpiresAt)
		}
	}
	return connect.NewResponse(resp), nil
}

// mapPasswordError 把 localauth 的错误码映射成 connect 码。
//
// ⚠️ 长度上下限【两条都要映射】。只映射下限时, 超长口令会落进
// internalErr 兜底变成 5xx —— 而超长这条无需任何凭据即可触发,
// 且专门命中用长 passphrase 的人。
func mapPasswordError(ctx context.Context, err error) error {
	switch localauth.CodeOf(err) {
	case localauth.CodeInvalidCredentials:
		return unauthenticated(err)
	case localauth.CodePasswordTooShort, localauth.CodePasswordTooLong:
		return invalidArg(err)
	case localauth.CodeLookupUnavailable:
		return internalErr(ctx, err)
	}
	// ⚠️ 旧的 service 层错误仍可能从别处冒出来, 一并映射。
	if errors.Is(err, service.ErrUserNotFound) {
		return notFound(err)
	}
	if errors.Is(err, service.ErrInvalidCredentials) {
		return unauthenticated(err)
	}
	// 第三方账号没有密码 —— "请求本身无意义"而非"凭证不对", 400 而非 401
	if errors.Is(err, service.ErrPasswordOpOnFederated) {
		return invalidArg(err)
	}
	return internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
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

// ============ 改邮箱 (批次四 ⑩) ============

func (a *UserAPI) RequestEmailChange(ctx context.Context, req *connect.Request[userv1.RequestEmailChangeRequest]) (*connect.Response[userv1.RequestEmailChangeResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	if err := a.svc.RequestEmailChange(ctx, userID, req.Msg.GetNewEmail(), req.Msg.GetClientIp()); err != nil {
		return nil, mapVerificationError(ctx, err)
	}
	return connect.NewResponse(&userv1.RequestEmailChangeResponse{}), nil
}

func (a *UserAPI) ConfirmEmailChange(ctx context.Context, req *connect.Request[userv1.ConfirmEmailChangeRequest]) (*connect.Response[userv1.ConfirmEmailChangeResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	out, err := a.svc.ConfirmEmailChange(ctx, service.ConfirmEmailChangeInput{
		UserID: userID, Code: req.Msg.GetCode(),
		CurrentSessionID: extractSessionID(req),
		UserAgent:        req.Msg.GetUserAgent(),
		ClientIP:         req.Msg.GetClientIp(),
	})
	if err != nil {
		return nil, mapVerificationError(ctx, err)
	}
	resp := &userv1.ConfirmEmailChangeResponse{
		OldEmail: out.OldEmail, NewEmail: out.NewEmail, RevokedSessions: int32(out.RevokedCount),
	}
	// ⚠️ 没能重签时留空 —— 前端据此提示"请重新登录"。⛔ 不填空串冒充。
	if re := out.Reissued; re.RefreshToken != "" {
		resp.RefreshToken, resp.AccessToken = re.RefreshToken, re.AccessToken
		if !re.Session.ExpiresAt.IsZero() {
			resp.RefreshExpiresAt = timestamppb.New(re.Session.ExpiresAt)
		}
		if !re.AccessExpiresAt.IsZero() {
			resp.AccessExpiresAt = timestamppb.New(re.AccessExpiresAt)
		}
	}
	return connect.NewResponse(resp), nil
}

// ============ 找回密码 ============

func (a *UserAPI) ForgotPassword(ctx context.Context, req *connect.Request[userv1.ForgotPasswordRequest]) (*connect.Response[userv1.ForgotPasswordResponse], error) {
	// 未登录, 不需 metadata。⭐ 对外永远成功 (除限流) —— 防枚举。
	if err := a.svc.ForgotPassword(ctx, req.Msg.GetEmail(), req.Msg.GetClientIp()); err != nil {
		return nil, mapVerificationError(ctx, err)
	}
	return connect.NewResponse(&userv1.ForgotPasswordResponse{}), nil
}

func (a *UserAPI) ResetPassword(ctx context.Context, req *connect.Request[userv1.ResetPasswordRequest]) (*connect.Response[userv1.ResetPasswordResponse], error) {
	// 未登录, 不需 metadata
	if _, err := a.svc.ResetPassword(ctx, req.Msg.GetEmail(), req.Msg.GetCode(), req.Msg.GetNewPassword()); err != nil {
		return nil, mapVerificationError(ctx, err)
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
		return nil, internalErr(ctx, err)
	}

	// ⚠️ 批量取权限而不是逐个查 —— N+1 在当前用户量下看不出来,
	// 但它是那种"数据长起来才暴露、而那时改起来最贵"的问题。
	ids := make([]binuuid.ID, 0, len(page.Items))
	for _, u := range page.Items {
		ids = append(ids, u.ID)
	}
	permsOf, err := a.svc.ListPermissionsBatch(ctx, ids)
	if err != nil {
		return nil, internalErr(ctx, err)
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
		return nil, internalErr(ctx, err)
	}

	return connect.NewResponse(&userv1.BanUserResponse{}), nil
}

// mapVerificationError 把批次四模块的错误码映射成 connect 码。
//
// ⚠️ CodeInvalidCode 对外是一个笼统的 400: 「根本没有 / 码错 / 已过期 / 试太多次」
// 都是它 —— 区分只发生在模块内部 (计不计 attempts)。
func mapVerificationError(ctx context.Context, err error) error {
	switch localauth.CodeOf(err) {
	case localauth.CodeTooManyRequests:
		return connect.NewError(connect.CodeResourceExhausted, err)
	case localauth.CodeInvalidCode:
		return invalidArg(err)
	case localauth.CodeUsernameTaken, localauth.CodeEmailTaken:
		return alreadyExists(err)
	case localauth.CodeAdmissionDenied:
		return permissionDenied(err)
	case localauth.CodeInvalidCredentials:
		return unauthenticated(err)
	case localauth.CodePasswordTooShort, localauth.CodePasswordTooLong:
		return invalidArg(err)
	case localauth.CodeLookupUnavailable:
		return internalErr(ctx, err)
	}
	if errors.Is(err, service.ErrUserNotFound) {
		return notFound(err)
	}
	return internalErr(ctx, err)
}
