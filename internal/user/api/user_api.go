package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/pkg/binuuid"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/user/service"
)

// UserAPI 实现 user.v1.UserServiceHandler。用户自己的事走 svc; 管理员对别人做的事走 accounts (account_api.go)。
type UserAPI struct {
	svc      service.UserService
	accounts service.AccountAdminService
	mail     *service.MailReporter
}

func NewUserAPI(svc service.UserService, accounts service.AccountAdminService, mail *service.MailReporter) *UserAPI {
	return &UserAPI{svc: svc, accounts: accounts, mail: mail}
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

// RequestPasswordChange 改密码的第一步: 往本人的邮箱寄验证码。
func (a *UserAPI) RequestPasswordChange(ctx context.Context, req *connect.Request[userv1.RequestPasswordChangeRequest]) (*connect.Response[userv1.RequestPasswordChangeResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	ctx = service.WithRequestOrigin(ctx, service.RequestOrigin{Address: req.Msg.GetClientIp(), AcceptLanguage: req.Msg.GetAcceptLanguage()})
	if err := a.svc.RequestPasswordChange(ctx, userID, localaccount.DeviceCredentials(req.Msg.GetDeviceCredentials())); err != nil {
		return nil, accountFailure(ctx, err, flowSignedIn)
	}
	return connect.NewResponse(&userv1.RequestPasswordChangeResponse{}), nil
}

// UpdatePassword 改密码的第二步: 凭验证码设新的, 全部设备退出。
func (a *UserAPI) UpdatePassword(ctx context.Context, req *connect.Request[userv1.UpdatePasswordRequest]) (*connect.Response[userv1.UpdatePasswordResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	ctx = service.WithRequestOrigin(ctx, service.RequestOrigin{Address: req.Msg.GetClientIp(), AcceptLanguage: req.Msg.GetAcceptLanguage()})
	out, err := a.svc.ChangePassword(ctx, service.PasswordChangeInput{
		UserID: userID, Code: req.Msg.GetCode(), New: req.Msg.GetNewPassword(), Device: localaccount.DeviceCredentials(req.Msg.GetDeviceCredentials()),
	})
	if err != nil {
		return nil, accountFailure(ctx, err, flowSignedIn)
	}
	set := passwordSetToProto(service.PasswordSet{Advice: out.Advice})
	return connect.NewResponse(&userv1.UpdatePasswordResponse{
		DeviceCredentials: string(out.Device),
		PasswordBreached:  set.GetPasswordBreached(), BreachCount: set.GetBreachCount(), BreachChecked: set.GetBreachChecked(),
	}), nil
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

// ============ 改邮箱 ============

func (a *UserAPI) RequestEmailChange(ctx context.Context, req *connect.Request[userv1.RequestEmailChangeRequest]) (*connect.Response[userv1.RequestEmailChangeResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	ctx = service.WithRequestOrigin(ctx, service.RequestOrigin{Address: req.Msg.GetClientIp(), AcceptLanguage: req.Msg.GetAcceptLanguage()})
	if err := a.svc.RequestEmailChange(ctx, userID, extractSessionID(req), req.Msg.GetNewEmail()); err != nil {
		return nil, accountFailure(ctx, err, flowSignedIn)
	}
	return connect.NewResponse(&userv1.RequestEmailChangeResponse{}), nil
}

func (a *UserAPI) ConfirmEmailChange(ctx context.Context, req *connect.Request[userv1.ConfirmEmailChangeRequest]) (*connect.Response[userv1.ConfirmEmailChangeResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	ctx = service.WithRequestOrigin(ctx, service.RequestOrigin{
		Address: req.Msg.GetClientIp(), UserAgent: req.Msg.GetUserAgent(), AcceptLanguage: req.Msg.GetAcceptLanguage(),
	})
	out, err := a.svc.ConfirmEmailChange(ctx, userID, extractSessionID(req), req.Msg.GetCode())
	if err != nil {
		return nil, accountFailure(ctx, err, flowSignedIn)
	}
	return connect.NewResponse(&userv1.ConfirmEmailChangeResponse{
		OldEmail: out.OldAddress, NewEmail: out.NewAddress, RevokedSessions: int32(out.RevokedSessions), Session: loginToProto(out.Login),
	}), nil
}

// ============ 近期认证 ============

func (a *UserAPI) Reauthenticate(ctx context.Context, req *connect.Request[userv1.ReauthenticateRequest]) (*connect.Response[userv1.ReauthenticateResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	ctx = service.WithRequestOrigin(ctx, service.RequestOrigin{Address: req.Msg.GetClientIp()})
	validUntil, err := a.svc.Reauthenticate(ctx, service.ReauthInput{
		UserID: userID, SessionID: extractSessionID(req), Password: req.Msg.GetPassword(), Device: localaccount.DeviceCredentials(req.Msg.GetDeviceCredentials()),
	})
	if errors.Is(err, service.ErrNoCurrentSession) {
		// ⭐ 唯一回 unauthenticated 的一种: 这台设备的登录真的已经不在了 (在别处被退出), 客户端就该去续期、续不成就回登录页
		return nil, unauthenticated(err)
	}
	if err != nil {
		return nil, accountFailure(ctx, err, flowReauth)
	}
	return connect.NewResponse(&userv1.ReauthenticateResponse{ValidUntil: timestampOrNil(validUntil)}), nil
}

func (a *UserAPI) GetSignIn(ctx context.Context, req *connect.Request[userv1.GetSignInRequest]) (*connect.Response[userv1.GetSignInResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	info, err := a.svc.GetSignIn(ctx, userID, extractSessionID(req))
	if err != nil {
		return nil, accountFailure(ctx, err, flowSignedIn)
	}
	return connect.NewResponse(&userv1.GetSignInResponse{
		Email:             info.Email,
		CanChangePassword: info.CanChangePassword, CanChangeEmail: info.CanChangeEmail,
		ReauthMethod: reauthMethods[info.ReauthMethod], ReauthValidUntil: timestampOrNil(info.ReauthValidUntil),
		ReauthWindowSeconds: int64(info.ReauthWindow / time.Second), EmailVerified: info.EmailVerified,
	}), nil
}

// ============ 找回密码 (未登录, 不需 metadata) ============

func (a *UserAPI) ForgotPassword(ctx context.Context, req *connect.Request[userv1.ForgotPasswordRequest]) (*connect.Response[userv1.ForgotPasswordResponse], error) {
	ctx = service.WithRequestOrigin(ctx, service.RequestOrigin{Address: req.Msg.GetClientIp(), AcceptLanguage: req.Msg.GetAcceptLanguage()})
	if err := a.svc.ForgotPassword(ctx, req.Msg.GetEmail(), localaccount.DeviceCredentials(req.Msg.GetDeviceCredentials())); err != nil {
		return nil, accountFailure(ctx, err, flowRecovery)
	}
	return connect.NewResponse(&userv1.ForgotPasswordResponse{}), nil
}

func (a *UserAPI) ResetPassword(ctx context.Context, req *connect.Request[userv1.ResetPasswordRequest]) (*connect.Response[userv1.ResetPasswordResponse], error) {
	ctx = service.WithRequestOrigin(ctx, service.RequestOrigin{
		Address: req.Msg.GetClientIp(), UserAgent: req.Msg.GetUserAgent(), AcceptLanguage: req.Msg.GetAcceptLanguage(),
	})
	set, err := a.svc.ResetPassword(ctx, service.PasswordResetInput{
		Address: req.Msg.GetEmail(), Code: req.Msg.GetCode(), Link: localaccount.RecoveryLinkToken(req.Msg.GetLinkToken()),
		New: req.Msg.GetNewPassword(), Device: localaccount.DeviceCredentials(req.Msg.GetDeviceCredentials()),
	})
	if err != nil {
		flow := flowRecovery
		if req.Msg.GetLinkToken() != "" {
			flow = flowRecoveryLink
		}
		return nil, accountFailure(ctx, err, flow)
	}
	return connect.NewResponse(&userv1.ResetPasswordResponse{Result: passwordSetToProto(set)}), nil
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
