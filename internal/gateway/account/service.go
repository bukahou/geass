// service.go: account BFF 编排层 (调 user 服务 AuthService)。
// 公开端点无需 metadata 透传, 直接 connect.NewRequest; 登录设备那三个用 client.NewMediaRequest 带上 x-user-id。
//
// 注: client_ip 与 user_agent 从网关的请求上下文注入 (见 pkg/clientsource 与 shared.WithClientHeaders)。
// 来源地址另用于下游的登录防护与发信限量; user_agent 只进登录历史与登录设备展示。
// 登录过的设备的凭据从 cookie 取、存回 cookie (见 devicecookie)。
package account

import (
	"context"

	"connectrpc.com/connect"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/devicecookie"
	"github.com/bukahou/geass/internal/gateway/shared"
	"github.com/bukahou/geass/pkg/clientsource"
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
		// 登录防护的 IP 维度降级, 账号维度照常。见 pkg/clientsource。
		ClientIp: clientsource.AddressFrom(ctx),
		// ⭐ 2026-10-10 补上: 此前密码登录不转交 UA, 登录设备页的设备名因此全为空。
		// 可读名称由 user 服务解析 (那是领域规则), 这里只转交原始值。
		UserAgent:         shared.UserAgentFrom(ctx),
		DeviceCredentials: devicecookie.Held(ctx),
	}))
	if err != nil {
		return nil, err
	}
	devicecookie.Store(ctx, resp.Msg.GetDeviceCredentials())
	return resp.Msg, nil
}

func (s *Service) SendRegisterCode(ctx context.Context, username, email string) error {
	_, err := s.user.Auth.SendRegisterCode(ctx, connect.NewRequest(&userv1.SendRegisterCodeRequest{
		Username: username,
		Email:    email,
		ClientIp: clientsource.AddressFrom(ctx), // 发码限流的 IP 维度, 与 Login 同一来源

		AcceptLanguage: shared.AcceptLanguageFrom(ctx),
	}))
	return err
}

// Register 返回整个响应 —— 泄露评估字段必须一路带到前端 (警告放行的前提是前端能提示)。
func (s *Service) Register(ctx context.Context, in RegisterInput) (*userv1.RegisterResponse, error) {
	resp, err := s.user.Auth.Register(ctx, connect.NewRequest(&userv1.RegisterRequest{
		Username: in.Username, Password: in.Password, Nickname: in.Nickname, Email: in.Email, Code: in.Code,
		ClientIp: clientsource.AddressFrom(ctx), UserAgent: shared.UserAgentFrom(ctx), DeviceCredentials: devicecookie.Held(ctx),
	}))
	if err != nil {
		return nil, err
	}
	devicecookie.Store(ctx, resp.Msg.GetSession().GetDeviceCredentials())
	return resp.Msg, nil
}

// RegisterInput 注册的第二步。
type RegisterInput struct{ Username, Password, Nickname, Email, Code string }

// SetupPassword 凭设定码设密码。
func (s *Service) SetupPassword(ctx context.Context, username, code, newPassword string) (*userv1.PasswordSet, error) {
	resp, err := s.user.Auth.SetupPassword(ctx, connect.NewRequest(&userv1.SetupPasswordRequest{
		Username: username, Code: code, NewPassword: newPassword,
		ClientIp: clientsource.AddressFrom(ctx), UserAgent: shared.UserAgentFrom(ctx), AcceptLanguage: shared.AcceptLanguageFrom(ctx),
		DeviceCredentials: devicecookie.Held(ctx),
	}))
	if err != nil {
		return nil, err
	}
	devicecookie.Store(ctx, resp.Msg.GetResult().GetSession().GetDeviceCredentials())
	return resp.Msg.GetResult(), nil
}

// AccountRules 注册、设密码的规则。
func (s *Service) AccountRules(ctx context.Context) (*userv1.GetAccountRulesResponse, error) {
	resp, err := s.user.Auth.GetAccountRules(ctx, connect.NewRequest(&userv1.GetAccountRulesRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	_, err := s.user.User.ForgotPassword(ctx, connect.NewRequest(&userv1.ForgotPasswordRequest{
		Email:          email,
		ClientIp:       clientsource.AddressFrom(ctx),
		AcceptLanguage: shared.AcceptLanguageFrom(ctx),
		// ⚠️ 两步都要带: 6 位码记在申请时的那台设备名下
		DeviceCredentials: devicecookie.Held(ctx),
	}))
	return err
}

// ResetPasswordInput 找回的第二步: Email 与 Code, 或 Link (二选一由下游核对)。
type ResetPasswordInput struct{ Email, Code, Link, NewPassword string }

func (s *Service) ResetPassword(ctx context.Context, in ResetPasswordInput) (*userv1.PasswordSet, error) {
	resp, err := s.user.User.ResetPassword(ctx, connect.NewRequest(&userv1.ResetPasswordRequest{
		Email: in.Email, Code: in.Code, LinkToken: in.Link, NewPassword: in.NewPassword,
		ClientIp: clientsource.AddressFrom(ctx), UserAgent: shared.UserAgentFrom(ctx), AcceptLanguage: shared.AcceptLanguageFrom(ctx),
		DeviceCredentials: devicecookie.Held(ctx),
	}))
	if err != nil {
		return nil, err
	}
	devicecookie.Store(ctx, resp.Msg.GetResult().GetSession().GetDeviceCredentials())
	return resp.Msg.GetResult(), nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*userv1.RefreshResponse, error) {
	resp, err := s.user.Auth.Refresh(ctx, connect.NewRequest(&userv1.RefreshRequest{
		RefreshToken: refreshToken,
		// UA 只用于给老会话补设备名 (见 user 服务 Refresh)
		UserAgent: shared.UserAgentFrom(ctx),
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	_, err := s.user.Auth.Logout(ctx, connect.NewRequest(&userv1.LogoutRequest{RefreshToken: refreshToken}))
	return err
}

// ListSessions 列出当前用户的活跃会话。
//
// ⚠️ user_id 与 sid 都来自 gateway 注入的 metadata, ⛔ 不在请求体里 ——
// 让客户端自己声明"我是谁"是一个越权入口。
func (s *Service) ListSessions(ctx context.Context) (*userv1.ListSessionsResponse, error) {
	resp, err := s.user.User.ListSessions(ctx, client.NewMediaRequest(ctx, &userv1.ListSessionsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

// RevokeSession 登出指定会话。⚠️ 下游按 (sessionID, userID) 双条件吊销 —— 防 IDOR。
func (s *Service) RevokeSession(ctx context.Context, sessionID int64) error {
	_, err := s.user.User.RevokeSession(ctx, client.NewMediaRequest(ctx, &userv1.RevokeSessionRequest{
		SessionId: sessionID,
	}))
	return err
}

// RevokeOtherSessions 一键登出其它设备。⭐ 保留当前会话。
func (s *Service) RevokeOtherSessions(ctx context.Context) (int32, error) {
	resp, err := s.user.User.RevokeAllSessions(ctx, client.NewMediaRequest(ctx, &userv1.RevokeAllSessionsRequest{}))
	if err != nil {
		return 0, err
	}
	return resp.Msg.GetRevoked(), nil
}
