// service.go: account BFF 编排层 (调 user 服务 AuthService)。
// 公开端点, 无需 metadata 透传, 直接 connect.NewRequest。
//
// 注: client_ip 与 user_agent 从网关的请求上下文注入 (见 shared.WithClientIP / WithUserAgent),
// 只进登录历史与登录设备展示, 不参与安全判断。
package account

import (
	"context"

	"connectrpc.com/connect"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/shared"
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
		// ⭐ 2026-10-10 补上: 此前密码登录不转交 UA, 登录设备页的设备名因此全为空。
		// 可读名称由 user 服务解析 (那是领域规则), 这里只转交原始值。
		UserAgent: shared.UserAgentFrom(ctx),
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
		ClientIp: shared.ClientIPFrom(ctx), // 发码限流的 IP 维度, 与 Login 同一来源
	}))
	return err
}

// Register 返回整个响应 —— 泄露评估字段必须一路带到前端 (警告放行的前提是前端能提示)。
func (s *Service) Register(ctx context.Context, username, password, nickname, email, code string) (*userv1.RegisterResponse, error) {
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
	return resp.Msg, nil
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	_, err := s.user.User.ForgotPassword(ctx, connect.NewRequest(&userv1.ForgotPasswordRequest{
		Email:    email,
		ClientIp: shared.ClientIPFrom(ctx),
	}))
	return err
}

// RequestEmailChange 给新地址发码 (批次四 ⑩)。⚠️ user_id / sid 来自 gateway 注入的 metadata。
func (s *Service) RequestEmailChange(ctx context.Context, newEmail string) error {
	_, err := s.user.User.RequestEmailChange(ctx, client.NewMediaRequest(ctx, &userv1.RequestEmailChangeRequest{
		NewEmail: newEmail,
		ClientIp: shared.ClientIPFrom(ctx),
	}))
	return err
}

// ConfirmEmailChange 用码确认。返回整个响应 —— 重签的新 token 必须带到前端。
func (s *Service) ConfirmEmailChange(ctx context.Context, code string) (*userv1.ConfirmEmailChangeResponse, error) {
	resp, err := s.user.User.ConfirmEmailChange(ctx, client.NewMediaRequest(ctx, &userv1.ConfirmEmailChangeRequest{
		Code: code, UserAgent: shared.UserAgentFrom(ctx), ClientIp: shared.ClientIPFrom(ctx),
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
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

// UpdatePassword 改口令 / 首次设密。
//
// ⚠️ 返回整个响应而不是只返回 error —— 下游带回来的两样东西
// 【都必须转发给前端】, 在 BFF 这一层丢掉任何一样都会造成一个安静的故障:
//
//	① 泄露警告 → 丢了等于 §14 这个检查根本不存在
//	② 重签的新 token → 丢了用户下一次请求就掉线(改密吊销了全部会话)
func (s *Service) UpdatePassword(
	ctx context.Context, oldPassword, newPassword string,
) (*userv1.UpdatePasswordResponse, error) {
	resp, err := s.user.User.UpdatePassword(ctx, client.NewMediaRequest(ctx, &userv1.UpdatePasswordRequest{
		OldPassword: oldPassword,
		NewPassword: newPassword,
		ClientIp:    shared.ClientIPFrom(ctx),
		UserAgent:   shared.UserAgentFrom(ctx),
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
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
