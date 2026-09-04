// service.go: account BFF 编排层 (调 user 服务 AuthService)。
// 公开端点, 无需 metadata 透传, 直接 connect.NewRequest。
//
// 注: client_ip 现已注入 (来自 CF-Connecting-IP, 见 shared.WithClientIP);
// device_info / user_agent 仍留空, 它们只进登录历史, 不参与安全判断。
package account

import (
	"context"

	"connectrpc.com/connect"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/internal/gateway/client"
	"github.com/bukahou/geass-v3/internal/gateway/shared"
)

type Service struct {
	user *client.UserClients
}

func NewService(user *client.UserClients) *Service {
	return &Service{user: user}
}

func (s *Service) Login(ctx context.Context, username, password string) (*userv1.LoginResponse, error) {
	resp, err := s.user.Auth.Login(ctx, connect.NewRequest(&userv1.LoginRequest{
		Username: username,
		Password: password,
		// ⚠️ 来源 IP 在 gateway 中间件里已解析好 (只认 CF-Connecting-IP),
		// 这里只是转交。空串表示解析不出来 —— user 服务据此把
		// 登录防护的 IP 维度降级, 账号维度照常。见 shared.WithClientIP。
		ClientIp: shared.ClientIPFrom(ctx),
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (s *Service) SendRegisterCode(ctx context.Context, username, email string) error {
	_, err := s.user.Auth.SendRegisterCode(ctx, connect.NewRequest(&userv1.SendRegisterCodeRequest{
		Username: username,
		Email:    email,
	}))
	return err
}

func (s *Service) Register(ctx context.Context, username, password, nickname, email, code string) (*userv1.User, error) {
	resp, err := s.user.Auth.Register(ctx, connect.NewRequest(&userv1.RegisterRequest{
		Username: username,
		Password: password,
		Nickname: nickname,
		Email:    email,
		Code:     code,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.User, nil
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	_, err := s.user.User.ForgotPassword(ctx, connect.NewRequest(&userv1.ForgotPasswordRequest{Email: email}))
	return err
}

func (s *Service) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	_, err := s.user.User.ResetPassword(ctx, connect.NewRequest(&userv1.ResetPasswordRequest{
		Email:       email,
		Code:        code,
		NewPassword: newPassword,
	}))
	return err
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*userv1.RefreshResponse, error) {
	resp, err := s.user.Auth.Refresh(ctx, connect.NewRequest(&userv1.RefreshRequest{RefreshToken: refreshToken}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	_, err := s.user.Auth.Logout(ctx, connect.NewRequest(&userv1.LogoutRequest{RefreshToken: refreshToken}))
	return err
}

// ===== 当前用户资料 (需登录, user_id 从 x-user-id metadata) =====
// 用 client.NewMediaRequest 透传 ctx 里的 x-user-id 给下游 UserService。

func (s *Service) GetCurrentUser(ctx context.Context) (*userv1.User, error) {
	resp, err := s.user.User.GetInfo(ctx, client.NewMediaRequest(ctx, &userv1.GetInfoRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.User, nil
}

func (s *Service) UpdateCurrentUser(ctx context.Context, name, email string) (*userv1.User, error) {
	resp, err := s.user.User.Update(ctx, client.NewMediaRequest(ctx, &userv1.UpdateRequest{Name: name, Email: email}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.User, nil
}

func (s *Service) UpdatePassword(ctx context.Context, oldPassword, newPassword string) error {
	_, err := s.user.User.UpdatePassword(ctx, client.NewMediaRequest(ctx, &userv1.UpdatePasswordRequest{
		OldPassword: oldPassword,
		NewPassword: newPassword,
	}))
	return err
}
