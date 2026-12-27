package service

import (
	"context"
	"errors"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/clientsource"
	"github.com/bukahou/gokit/localauth"
)

// ============ 找回密码 (批次四 ④) / 改邮箱 (⑩) —— 编排整个在模块 ============
//
// ⚠️ 2026-09-05 实测的接管链 (改邮箱不验证 → 找回码发往攻击者地址) 就是从这两条
// 流程各自的应用侧实现里长出来的。现在它们的顺序与判据都在 localauth 里,
// 本文件只做类型转换。

func (s *userService) ForgotPassword(ctx context.Context, email, clientIP string) error {
	if s.recovery == nil {
		return errors.New("找回守卫未装配")
	}
	return s.recovery.Request(ctx, email, clientsource.KeyOf(clientIP))
}

func (s *userService) ResetPassword(ctx context.Context, email, code, newPwd string) (localauth.PasswordAdvice, error) {
	if s.recovery == nil {
		return localauth.PasswordAdvice{}, errors.New("找回守卫未装配")
	}
	return s.recovery.Complete(ctx, localauth.CompleteRequest{Address: email, Code: code, NewPassword: newPwd})
}

// ConfirmEmailChangeInput 确认改邮箱。
type ConfirmEmailChangeInput struct {
	UserID           binuuid.ID
	Code             string
	CurrentSessionID string
	// UserAgent 原始 User-Agent (网关转交), 重签的会话由 sessionDeviceInfo 解析成设备名。
	UserAgent string
	ClientIP  string
}

func (s *userService) RequestEmailChange(ctx context.Context, userID binuuid.ID, newEmail, clientIP string) error {
	if s.emailChange == nil {
		return errors.New("改邮箱守卫未装配")
	}
	return s.emailChange.Request(ctx, localauth.EmailChangeRequest{
		UserID: userID.String(), NewEmail: newEmail, ClientIP: clientsource.KeyOf(clientIP),
	})
}

func (s *userService) ConfirmEmailChange(ctx context.Context, in ConfirmEmailChangeInput) (localauth.EmailChangeOutcome, error) {
	if s.emailChange == nil {
		return localauth.EmailChangeOutcome{}, errors.New("改邮箱守卫未装配")
	}
	return s.emailChange.Confirm(ctx, localauth.EmailChangeConfirm{
		UserID: in.UserID.String(), Code: in.Code, CurrentSessionID: in.CurrentSessionID,
		DeviceInfo: sessionDeviceInfo(in.UserAgent, ""), ClientIP: in.ClientIP,
	})
}
