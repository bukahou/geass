package profile

import (
	"context"

	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/devicecookie"
	"github.com/bukahou/geass/internal/gateway/shared"
	"github.com/bukahou/geass/pkg/clientsource"
)

// 账号与安全: 用什么登录、近期认证、改密、改邮箱。规则都在下游 (user 服务里的身份内核), 这里只转交与换形状。
//
// ⭐ 改密、改邮箱之后, 当前设备原来的会话已经失效, 回答里带着新的一条; 没带就说明要重新登录 (signInAgain)。

// GetMySignIn GET /api/v2/me/sign-in
func (h *Handler) GetMySignIn(ctx context.Context, _ api.GetMySignInRequestObject) (api.GetMySignInResponseObject, error) {
	resp, err := h.user.GetSignIn(ctx, client.NewMediaRequest(ctx, &userv1.GetSignInRequest{}))
	if err != nil {
		return nil, err
	}
	return api.GetMySignIn200JSONResponse(toMySignIn(resp.Msg)), nil
}

// Reauthenticate POST /api/v2/me/reauth
func (h *Handler) Reauthenticate(ctx context.Context, req api.ReauthenticateRequestObject) (api.ReauthenticateResponseObject, error) {
	resp, err := h.user.Reauthenticate(ctx, client.NewMediaRequest(ctx, &userv1.ReauthenticateRequest{
		Password: req.Body.Password, ClientIp: clientsource.AddressFrom(ctx), DeviceCredentials: devicecookie.Held(ctx),
	}))
	if err != nil {
		return nil, err
	}
	return api.Reauthenticate200JSONResponse(api.ReauthResult{ValidUntil: resp.Msg.GetValidUntil().AsTime()}), nil
}

// StartMyPasswordChange POST /api/v2/me/password/start —— 往本人的邮箱寄验证码。
func (h *Handler) StartMyPasswordChange(ctx context.Context, _ api.StartMyPasswordChangeRequestObject) (api.StartMyPasswordChangeResponseObject, error) {
	_, err := h.user.RequestPasswordChange(ctx, client.NewMediaRequest(ctx, &userv1.RequestPasswordChangeRequest{
		ClientIp: clientsource.AddressFrom(ctx), AcceptLanguage: shared.AcceptLanguageFrom(ctx), DeviceCredentials: devicecookie.Held(ctx),
	}))
	if err != nil {
		return nil, err
	}
	return api.StartMyPasswordChange204Response{}, nil
}

// ChangeMyPassword POST /api/v2/me/password —— 凭验证码设新的; 全部设备退出, 当前这台也是。
func (h *Handler) ChangeMyPassword(ctx context.Context, req api.ChangeMyPasswordRequestObject) (api.ChangeMyPasswordResponseObject, error) {
	resp, err := h.user.UpdatePassword(ctx, client.NewMediaRequest(ctx, &userv1.UpdatePasswordRequest{
		Code: req.Body.Code, NewPassword: req.Body.NewPassword,
		ClientIp: clientsource.AddressFrom(ctx), AcceptLanguage: shared.AcceptLanguageFrom(ctx), DeviceCredentials: devicecookie.Held(ctx),
	}))
	if err != nil {
		return nil, err
	}
	// 这台也退出了, 但它还是登录过的设备
	devicecookie.Store(ctx, resp.Msg.GetDeviceCredentials())
	out := api.PasswordSetResult{
		SignInAgain:      true,
		PasswordBreached: resp.Msg.GetPasswordBreached(), BreachChecked: resp.Msg.GetBreachChecked(),
	}
	if n := resp.Msg.GetBreachCount(); n > 0 {
		out.BreachCount = &n
	}
	return api.ChangeMyPassword200JSONResponse(out), nil
}

// StartMyEmailChange POST /api/v2/me/email/start
func (h *Handler) StartMyEmailChange(ctx context.Context, req api.StartMyEmailChangeRequestObject) (api.StartMyEmailChangeResponseObject, error) {
	_, err := h.user.RequestEmailChange(ctx, client.NewMediaRequest(ctx, &userv1.RequestEmailChangeRequest{
		NewEmail: req.Body.Email, ClientIp: clientsource.AddressFrom(ctx), AcceptLanguage: shared.AcceptLanguageFrom(ctx),
	}))
	if err != nil {
		return nil, err
	}
	return api.StartMyEmailChange204Response{}, nil
}

// ConfirmMyEmailChange POST /api/v2/me/email/confirm
func (h *Handler) ConfirmMyEmailChange(ctx context.Context, req api.ConfirmMyEmailChangeRequestObject) (api.ConfirmMyEmailChangeResponseObject, error) {
	resp, err := h.user.ConfirmEmailChange(ctx, client.NewMediaRequest(ctx, &userv1.ConfirmEmailChangeRequest{
		Code: req.Body.Code, ClientIp: clientsource.AddressFrom(ctx), UserAgent: shared.UserAgentFrom(ctx), AcceptLanguage: shared.AcceptLanguageFrom(ctx),
	}))
	if err != nil {
		return nil, err
	}
	session := toSession(resp.Msg.GetSession())
	return api.ConfirmMyEmailChange200JSONResponse(api.EmailChangeResult{Email: resp.Msg.GetNewEmail(), Session: session, SignInAgain: session == nil}), nil
}

// toSession 当前设备换上的新登录; 没换成给 nil。
func toSession(r *userv1.LoginResponse) *api.AuthResult {
	if r == nil {
		return nil
	}
	return &api.AuthResult{
		AccessToken: r.GetAccessToken(), RefreshToken: r.GetRefreshToken(),
		AccessExpiresAt: timePtr(r.GetAccessExpiresAt()), RefreshExpiresAt: timePtr(r.GetRefreshExpiresAt()), User: toAuthUser(r.GetUser()),
	}
}

var reauthMethods = map[userv1.ReauthMethod]api.ReauthMethod{
	userv1.ReauthMethod_REAUTH_METHOD_PASSWORD:    api.ReauthMethodPassword,
	userv1.ReauthMethod_REAUTH_METHOD_THIRD_PARTY: api.ReauthMethodThirdParty,
}

func toMySignIn(m *userv1.GetSignInResponse) api.MySignIn {
	out := api.MySignIn{
		Email:             optStr(m.GetEmail()),
		CanChangePassword: m.GetCanChangePassword(), CanChangeEmail: m.GetCanChangeEmail(),
		ReauthMethod: reauthMethods[m.GetReauthMethod()], ReauthValid: m.GetReauthValidUntil() != nil, ReauthValidUntil: timePtr(m.GetReauthValidUntil()),
		ReauthWindowSeconds: m.GetReauthWindowSeconds(),
	}
	if out.Email != nil {
		out.EmailVerified = new(m.GetEmailVerified())
	}
	return out
}

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
