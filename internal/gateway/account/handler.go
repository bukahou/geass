// handler.go: account BFF 的 api 层 (登录/注册/刷新/登出)。
package account

import (
	"context"
	"errors"
	"slices"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi"
	"github.com/bukahou/geass/internal/gateway/client"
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
	if err := withinLimits(bodyField{"username", request.Body.Username, maxLoginName}, bodyField{"password", request.Body.Password, maxPassword}); err != nil {
		return nil, err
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
	if err := withinLimits(bodyField{"username", request.Body.Username, maxLoginName}, bodyField{"email", request.Body.Email, maxEmail}); err != nil {
		return nil, err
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
	in := RegisterInput{
		Username: request.Body.Username, Password: request.Body.Password, Nickname: strOrEmpty(request.Body.Nickname),
		Email: request.Body.Email, Code: request.Body.Code,
	}
	if err := withinLimits(
		bodyField{"username", in.Username, maxLoginName}, bodyField{"password", in.Password, maxPassword}, bodyField{"nickname", in.Nickname, maxNickname},
		bodyField{"email", in.Email, maxEmail}, bodyField{"code", in.Code, maxCode},
	); err != nil {
		return nil, err
	}
	resp, err := h.svc.Register(ctx, in)
	if err != nil {
		return nil, err
	}
	out := api.RegistrationResult{
		User:             toAuthUserDTO(resp.GetUser()),
		PasswordBreached: resp.GetPasswordBreached(),
		BreachChecked:    resp.GetBreachChecked(),
		BreachCount:      positiveOrNil(resp.GetBreachCount()),
		Session:          toSessionDTO(resp.GetSession()),
	}
	return api.Register200JSONResponse(out), nil
}

func (h *Handler) ForgotPassword(ctx context.Context, request api.ForgotPasswordRequestObject) (api.ForgotPasswordResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := withinLimits(bodyField{"email", request.Body.Email, maxEmail}); err != nil {
		return nil, err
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
	in := ResetPasswordInput{
		Email: strOrEmpty(request.Body.Email), Code: strOrEmpty(request.Body.Code), Link: strOrEmpty(request.Body.Link), NewPassword: request.Body.NewPassword,
	}
	if err := withinLimits(
		bodyField{"email", in.Email, maxEmail}, bodyField{"code", in.Code, maxCode}, bodyField{"link", in.Link, maxLink},
		bodyField{"newPassword", in.NewPassword, maxPassword},
	); err != nil {
		return nil, err
	}
	set, err := h.svc.ResetPassword(ctx, in)
	if err != nil {
		return nil, err
	}
	return api.ResetPassword200JSONResponse(toPasswordSetDTO(set)), nil
}

// SetupPassword 凭管理员给的设定码设密码。
func (h *Handler) SetupPassword(ctx context.Context, request api.SetupPasswordRequestObject) (api.SetupPasswordResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := withinLimits(
		bodyField{"username", request.Body.Username, maxLoginName}, bodyField{"code", request.Body.Code, maxCode},
		bodyField{"newPassword", request.Body.NewPassword, maxPassword},
	); err != nil {
		return nil, err
	}
	set, err := h.svc.SetupPassword(ctx, request.Body.Username, request.Body.Code, request.Body.NewPassword)
	if err != nil {
		return nil, err
	}
	return api.SetupPassword200JSONResponse(toPasswordSetDTO(set)), nil
}

// GetAccountRules 注册、设密码的页面要的规则。
func (h *Handler) GetAccountRules(ctx context.Context, _ api.GetAccountRulesRequestObject) (api.GetAccountRulesResponseObject, error) {
	rules, err := h.svc.AccountRules(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetAccountRules200JSONResponse(toAccountRulesDTO(rules)), nil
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
	sortSessions(items)
	return api.ListSessions200JSONResponse{Items: items}, nil
}

// sortSessions 登录设备的顺序: 当前会话第一, 其余按最近活跃从近到远, 没有记录的排最后; 同样的保持下游给的先后。
func sortSessions(items []api.SessionItem) {
	slices.SortStableFunc(items, func(a, b api.SessionItem) int {
		if a.IsCurrent != b.IsCurrent {
			if a.IsCurrent {
				return -1
			}
			return 1
		}
		switch {
		case a.LastActiveAt == nil && b.LastActiveAt == nil:
			return 0
		case a.LastActiveAt == nil:
			return 1
		case b.LastActiveAt == nil:
			return -1
		}
		return b.LastActiveAt.Compare(*a.LastActiveAt)
	})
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
