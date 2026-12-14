package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/user/service"
)

// AuthAPI 实现 user.v1.AuthServiceHandler (Login / Register / Logout / Refresh)。
type AuthAPI struct {
	svc service.AuthService
}

func NewAuthAPI(svc service.AuthService) *AuthAPI {
	return &AuthAPI{svc: svc}
}

var _ userv1connect.AuthServiceHandler = (*AuthAPI)(nil)

// ============ Login ============

func (a *AuthAPI) Login(ctx context.Context, req *connect.Request[userv1.LoginRequest]) (*connect.Response[userv1.LoginResponse], error) {
	result, err := a.svc.Login(ctx, service.LoginInput{
		Username:   req.Msg.GetUsername(),
		Password:   req.Msg.GetPassword(),
		ClientIP:   req.Msg.GetClientIp(),
		DeviceInfo: req.Msg.GetDeviceInfo(),
		UserAgent:  req.Msg.GetUserAgent(),
	})
	if errors.Is(err, service.ErrInvalidCredentials) {
		return nil, unauthenticated(err)
	}
	if errors.Is(err, service.ErrUserBanned) {
		return nil, permissionDenied(err)
	}
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&userv1.LoginResponse{
		AccessToken:      result.AccessToken,
		RefreshToken:     result.RefreshToken,
		AccessExpiresAt:  timestamppb.New(result.AccessExpiresAt),
		RefreshExpiresAt: timestamppb.New(result.RefreshExpiresAt),
		User:             userToProto(result.User, result.Permissions),
	})
	return resp, nil
}

// ============ SendRegisterCode ============

// LoginWithIdentity 第三方身份登录。
//
// ⚠️ 本端点【不做任何密码学验证】—— 调用方 (gateway) 已经完成 id_token 验签、
// nonce 比对、aud/iss/exp 校验。能调到这里就等于已经证明了身份。
//
// 推论: 它【绝不可】暴露到公网。user 服务只监听内网, gateway 是唯一入口 ——
// 这一点与其他"公开端点"(Login / Register) 有本质区别, 后者自带认证。
func (a *AuthAPI) LoginWithIdentity(ctx context.Context, req *connect.Request[userv1.LoginWithIdentityRequest]) (*connect.Response[userv1.LoginResponse], error) {
	if req.Msg.GetProvider() == "" || req.Msg.GetSubject() == "" {
		// 缺这两个就无从认账 —— 建号会建出一条谁也对应不上的记录
		return nil, invalidArg(errors.New("provider 与 subject 不能为空"))
	}

	result, err := a.svc.LoginWithIdentity(ctx, service.FederatedLoginInput{
		Provider:          req.Msg.GetProvider(),
		Subject:           req.Msg.GetSubject(),
		Email:             req.Msg.GetEmail(),
		Name:              req.Msg.GetName(),
		PreferredUsername: req.Msg.GetPreferredUsername(),
		AvatarURL:         req.Msg.GetAvatarUrl(),
		ClientIP:          req.Msg.GetClientIp(),
		DeviceInfo:        req.Msg.GetDeviceInfo(),
		UserAgent:         req.Msg.GetUserAgent(),
	})
	if errors.Is(err, service.ErrUserBanned) {
		return nil, permissionDenied(err)
	}
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	// 与密码登录返回同一个 LoginResponse —— 出口只有一个, 上层不必分辨来路
	return connect.NewResponse(&userv1.LoginResponse{
		AccessToken:      result.AccessToken,
		RefreshToken:     result.RefreshToken,
		AccessExpiresAt:  timestamppb.New(result.AccessExpiresAt),
		RefreshExpiresAt: timestamppb.New(result.RefreshExpiresAt),
		User:             userToProto(result.User, result.Permissions),
	}), nil
}

func (a *AuthAPI) SendRegisterCode(ctx context.Context, req *connect.Request[userv1.SendRegisterCodeRequest]) (*connect.Response[userv1.SendRegisterCodeResponse], error) {
	err := a.svc.SendRegisterCode(ctx, service.SendRegisterCodeInput{
		Username: req.Msg.GetUsername(),
		Email:    req.Msg.GetEmail(),
		ClientIP: req.Msg.GetClientIp(),
	})
	if err != nil {
		return nil, mapVerificationError(ctx, err)
	}
	return connect.NewResponse(&userv1.SendRegisterCodeResponse{}), nil
}

// ============ Register ============

func (a *AuthAPI) Register(ctx context.Context, req *connect.Request[userv1.RegisterRequest]) (*connect.Response[userv1.RegisterResponse], error) {
	user, advice, err := a.svc.Register(ctx, service.RegisterInput{
		Username: req.Msg.GetUsername(),
		Password: req.Msg.GetPassword(),
		Nickname: req.Msg.GetNickname(),
		Email:    req.Msg.GetEmail(),
		Code:     req.Msg.GetCode(),
	})
	if err != nil {
		return nil, mapVerificationError(ctx, err)
	}
	return connect.NewResponse(&userv1.RegisterResponse{
		User: userToProto(user, nil), // ⭐ 新注册用户权限集为空, 这是正确的
		// ⭐ 泄露评估必须带出去 —— 警告放行的前提是前端能提示。
		PasswordBreached: advice.Breached,
		BreachCount:      int64(advice.BreachCount),
		BreachChecked:    advice.Checked,
	}), nil
}

// ============ Logout ============

func (a *AuthAPI) Logout(ctx context.Context, req *connect.Request[userv1.LogoutRequest]) (*connect.Response[userv1.LogoutResponse], error) {
	if err := a.svc.Logout(ctx, req.Msg.GetRefreshToken()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&userv1.LogoutResponse{}), nil
}

// ============ Refresh ============

func (a *AuthAPI) Refresh(ctx context.Context, req *connect.Request[userv1.RefreshRequest]) (*connect.Response[userv1.RefreshResponse], error) {
	result, err := a.svc.Refresh(ctx, req.Msg.GetRefreshToken(), req.Msg.GetUserAgent())
	// ⭐ 续期只有两类失败: 令牌问题 (含账号停用、改密后的旧会话) → 401, 其余 → 内部错误。
	// 账号不可用由会话守卫判定并归入令牌问题, 所以这里没有 403。
	if errors.Is(err, service.ErrInvalidRefreshToken) {
		return nil, unauthenticated(err)
	}
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&userv1.RefreshResponse{
		AccessToken:     result.AccessToken,
		AccessExpiresAt: timestamppb.New(result.AccessExpiresAt),
		// ⭐ 轮换出的新 refresh。⛔ 不返回它的话客户端无从更新,
		// 下一次刷新必然失败, 而且旧 token 再来会被判成重放。
		RefreshToken:     result.RefreshToken,
		RefreshExpiresAt: timestamppb.New(result.RefreshExpiresAt),
	})
	return resp, nil
}
