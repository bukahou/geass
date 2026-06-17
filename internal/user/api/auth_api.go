package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/gen/user/v1/userv1connect"
	"github.com/bukahou/geass-v3/internal/user/password"
	"github.com/bukahou/geass-v3/internal/user/service"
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
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&userv1.LoginResponse{
		AccessToken:      result.AccessToken,
		RefreshToken:     result.RefreshToken,
		AccessExpiresAt:  timestamppb.New(result.AccessExpiresAt),
		RefreshExpiresAt: timestamppb.New(result.RefreshExpiresAt),
		User:             userToProto(result.User),
	})
	return resp, nil
}

// ============ SendRegisterCode ============

func (a *AuthAPI) SendRegisterCode(ctx context.Context, req *connect.Request[userv1.SendRegisterCodeRequest]) (*connect.Response[userv1.SendRegisterCodeResponse], error) {
	err := a.svc.SendRegisterCode(ctx, service.SendRegisterCodeInput{
		Username: req.Msg.GetUsername(),
		Email:    req.Msg.GetEmail(),
	})
	if errors.Is(err, service.ErrUsernameTaken) || errors.Is(err, service.ErrEmailTaken) {
		return nil, alreadyExists(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&userv1.SendRegisterCodeResponse{}), nil
}

// ============ Register ============

func (a *AuthAPI) Register(ctx context.Context, req *connect.Request[userv1.RegisterRequest]) (*connect.Response[userv1.RegisterResponse], error) {
	user, err := a.svc.Register(ctx, service.RegisterInput{
		Username: req.Msg.GetUsername(),
		Password: req.Msg.GetPassword(),
		Nickname: req.Msg.GetNickname(),
		Email:    req.Msg.GetEmail(),
		Code:     req.Msg.GetCode(),
	})
	if errors.Is(err, service.ErrUsernameTaken) || errors.Is(err, service.ErrEmailTaken) {
		return nil, alreadyExists(err)
	}
	if errors.Is(err, service.ErrInvalidCode) {
		return nil, invalidArg(err)
	}
	if errors.Is(err, password.ErrTooShort) {
		return nil, invalidArg(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&userv1.RegisterResponse{User: userToProto(user)})
	return resp, nil
}

// ============ Logout ============

func (a *AuthAPI) Logout(ctx context.Context, req *connect.Request[userv1.LogoutRequest]) (*connect.Response[userv1.LogoutResponse], error) {
	if err := a.svc.Logout(ctx, req.Msg.GetRefreshToken()); err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&userv1.LogoutResponse{}), nil
}

// ============ Refresh ============

func (a *AuthAPI) Refresh(ctx context.Context, req *connect.Request[userv1.RefreshRequest]) (*connect.Response[userv1.RefreshResponse], error) {
	result, err := a.svc.Refresh(ctx, req.Msg.GetRefreshToken())
	if errors.Is(err, service.ErrInvalidRefreshToken) {
		return nil, unauthenticated(err)
	}
	if errors.Is(err, service.ErrUserBanned) {
		return nil, permissionDenied(err)
	}
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&userv1.RefreshResponse{
		AccessToken:     result.AccessToken,
		AccessExpiresAt: timestamppb.New(result.AccessExpiresAt),
	})
	return resp, nil
}
