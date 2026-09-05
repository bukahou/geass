// handler.go: account BFF 的 api 层 (登录/注册/刷新/登出)。
package account

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Handler struct {
	svc *Service
}

func NewHandler(user *client.UserClients) *Handler {
	return &Handler{svc: NewService(user)}
}

func (h *Handler) Login(ctx context.Context, request api.LoginRequestObject) (api.LoginResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	resp, err := h.svc.Login(ctx, request.Body.Username, request.Body.Password)
	if err != nil {
		return nil, err
	}
	return api.Login200JSONResponse(toAuthResultDTO(resp)), nil
}

func (h *Handler) SendRegisterCode(ctx context.Context, request api.SendRegisterCodeRequestObject) (api.SendRegisterCodeResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.SendRegisterCode(ctx, request.Body.Username, request.Body.Email); err != nil {
		return nil, err
	}
	return api.SendRegisterCode204Response{}, nil
}

func (h *Handler) Register(ctx context.Context, request api.RegisterRequestObject) (api.RegisterResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	nickname := ""
	if request.Body.Nickname != nil {
		nickname = *request.Body.Nickname
	}
	resp, err := h.svc.Register(ctx, request.Body.Username, request.Body.Password, nickname, request.Body.Email, request.Body.Code)
	if err != nil {
		return nil, err
	}
	out := api.RegistrationResult{
		User:             toAuthUserDTO(resp.GetUser()),
		PasswordBreached: resp.GetPasswordBreached(),
		BreachChecked:    resp.GetBreachChecked(),
	}
	if n := resp.GetBreachCount(); n > 0 {
		out.BreachCount = &n
	}
	return api.Register200JSONResponse(out), nil
}

// ============ 改邮箱 (批次四 ⑩) ============

func (h *Handler) RequestEmailChange(ctx context.Context, request api.RequestEmailChangeRequestObject) (api.RequestEmailChangeResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.RequestEmailChange(ctx, string(request.Body.NewEmail)); err != nil {
		return nil, err
	}
	return api.RequestEmailChange204Response{}, nil
}

func (h *Handler) ConfirmEmailChange(ctx context.Context, request api.ConfirmEmailChangeRequestObject) (api.ConfirmEmailChangeResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	resp, err := h.svc.ConfirmEmailChange(ctx, request.Body.Code)
	if err != nil {
		return nil, err
	}
	out := api.EmailChangeResult{
		OldEmail: resp.GetOldEmail(), NewEmail: resp.GetNewEmail(), RevokedSessions: int(resp.GetRevokedSessions()),
	}
	// ⚠️ 没能重签时留空 —— 前端据此提示重新登录。
	if t := resp.GetRefreshToken(); t != "" {
		out.RefreshToken = &t
		if at := resp.GetAccessToken(); at != "" {
			out.AccessToken = &at
		}
		if ts := resp.GetAccessExpiresAt(); ts != nil {
			v := ts.AsTime()
			out.AccessExpiresAt = &v
		}
		if ts := resp.GetRefreshExpiresAt(); ts != nil {
			v := ts.AsTime()
			out.RefreshExpiresAt = &v
		}
	}
	return api.ConfirmEmailChange200JSONResponse(out), nil
}

func (h *Handler) ForgotPassword(ctx context.Context, request api.ForgotPasswordRequestObject) (api.ForgotPasswordResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	// 防枚举: 即使邮箱不存在也返 204 (底层不报错)
	if err := h.svc.ForgotPassword(ctx, request.Body.Email); err != nil {
		return nil, err
	}
	return api.ForgotPassword204Response{}, nil
}

func (h *Handler) ResetPassword(ctx context.Context, request api.ResetPasswordRequestObject) (api.ResetPasswordResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.ResetPassword(ctx, request.Body.Email, request.Body.Code, request.Body.NewPassword); err != nil {
		return nil, err
	}
	return api.ResetPassword204Response{}, nil
}

func (h *Handler) RefreshToken(ctx context.Context, request api.RefreshTokenRequestObject) (api.RefreshTokenResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	resp, err := h.svc.Refresh(ctx, request.Body.RefreshToken)
	if err != nil {
		return nil, err
	}
	return api.RefreshToken200JSONResponse(toRefreshResultDTO(resp)), nil
}

func (h *Handler) Logout(ctx context.Context, request api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.Logout(ctx, request.Body.RefreshToken); err != nil {
		return nil, err
	}
	return api.Logout204Response{}, nil
}

// ===== 当前用户资料 (需登录) =====

// GetCurrentUserPost POST /api/user/info — 当前用户信息 (POST 版, 空 body)。
func (h *Handler) GetCurrentUserPost(ctx context.Context, _ api.GetCurrentUserPostRequestObject) (api.GetCurrentUserPostResponseObject, error) {
	user, err := h.svc.GetCurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetCurrentUserPost200JSONResponse(toAuthUserDTO(user)), nil
}

func (h *Handler) UpdateCurrentUser(ctx context.Context, request api.UpdateCurrentUserRequestObject) (api.UpdateCurrentUserResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	user, err := h.svc.UpdateCurrentUser(ctx, request.Body.Name, request.Body.Email)
	if err != nil {
		return nil, err
	}
	return api.UpdateCurrentUser200JSONResponse(toAuthUserDTO(user)), nil
}

func (h *Handler) UpdatePassword(ctx context.Context, request api.UpdatePasswordRequestObject) (api.UpdatePasswordResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	// ⚠️ oldPassword 现在是可选的(首次设密时没有旧口令)。
	// ⛔ 但"能否省略"由下游按库里有没有 hash 判定 —— 这里不做任何放行判断,
	// 空值原样传下去即可。
	var oldPwd string
	if request.Body.OldPassword != nil {
		oldPwd = *request.Body.OldPassword
	}
	resp, err := h.svc.UpdatePassword(ctx, oldPwd, request.Body.NewPassword)
	if err != nil {
		return nil, err
	}

	out := api.PasswordChangeResult{
		PasswordBreached: resp.GetPasswordBreached(),
		BreachChecked:    resp.GetBreachChecked(),
		RevokedSessions:  int(resp.GetRevokedSessions()),
	}
	if n := resp.GetBreachCount(); n > 0 {
		out.BreachCount = &n
	}
	// ⚠️ 重签可能没发生 —— 此时这几个字段留空, 前端据此提示"请重新登录"。
	// ⛔ 不要填一个空串让前端以为拿到了 token。
	if t := resp.GetRefreshToken(); t != "" {
		out.RefreshToken = &t
		if at := resp.GetAccessToken(); at != "" {
			out.AccessToken = &at
		}
		if ts := resp.GetAccessExpiresAt(); ts != nil {
			v := ts.AsTime()
			out.AccessExpiresAt = &v
		}
		if ts := resp.GetRefreshExpiresAt(); ts != nil {
			v := ts.AsTime()
			out.RefreshExpiresAt = &v
		}
	}
	return api.UpdatePassword200JSONResponse(out), nil
}

// ============ 会话管理 (批次二) ============

// ListSessions 列出我的活跃会话。
//
// ⭐ 每条带 isCurrent —— 服务端用 access token 的 sid claim 判定。
// ⛔ 不返回任何凭证。
func (h *Handler) ListSessions(ctx context.Context, _ api.ListSessionsRequestObject) (api.ListSessionsResponseObject, error) {
	resp, err := h.svc.ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]api.SessionItem, 0, len(resp.GetItems()))
	for _, s := range resp.GetItems() {
		items = append(items, toSessionItemDTO(s))
	}
	return api.ListSessions200JSONResponse{Items: items}, nil
}

// RevokeSession 登出指定设备。
//
// ⚠️ 下游按 (sessionID, userID) 双条件吊销 —— ⛔ 只按 sessionID 是一个 IDOR。
// 这里【不做】归属校验: 校验放在能看见 user_id 的那一层, 网关只做转发。
func (h *Handler) RevokeSession(ctx context.Context, request api.RevokeSessionRequestObject) (api.RevokeSessionResponseObject, error) {
	if err := h.svc.RevokeSession(ctx, int64(request.Id)); err != nil {
		return nil, err
	}
	return api.RevokeSession204Response{}, nil
}

// RevokeOtherSessions 一键登出其它设备。⭐ 保留当前会话。
func (h *Handler) RevokeOtherSessions(ctx context.Context, _ api.RevokeOtherSessionsRequestObject) (api.RevokeOtherSessionsResponseObject, error) {
	n, err := h.svc.RevokeOtherSessions(ctx)
	if err != nil {
		return nil, err
	}
	return api.RevokeOtherSessions200JSONResponse{Revoked: n}, nil
}
