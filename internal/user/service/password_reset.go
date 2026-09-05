// password_reset.go: 找回密码流程 (发码 + 凭码重置)。
//
// 与 email_verification.go 同为邮箱验证码驱动, 但业务目的不同 (证明邮箱归属 vs 重置凭据),
// 故分开成两个文件而非合并成一个 "email flow"。
package service

import (
	"context"
	"errors"
	"time"

	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/password"
	"github.com/bukahou/geass-v3/internal/user/verification"
)

// ============ 找回密码 ============

// ForgotPassword 发重置密码验证码 (6 位数字, key=email, 10min)。
// 防枚举: 即使 email 不存在也返成功 (只是不发码)。
func (s *userService) ForgotPassword(ctx context.Context, email string) error {
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return err
	}
	// ⭐ 18.3.1: 重置码【只能】发往本应用验证过的地址。
	//
	// ⚠️ "用户不存在"与"存在但地址未验证"必须是【逐字节同一处置】——
	// 同一个 return nil, 不发码, 不生成任何存储 key。两者对外不可区分,
	// 否则攻击者能用响应差异枚举"哪些邮箱被注册过"。
	//
	// ⚠️⚠️ 下面 ResetPassword 那句"第三方账号走不到这里因为 email 是 NULL"
	// 曾是这条路径唯一的防线, 而它被 PUT /api/user 绕过了(email 可被用户改写,
	// email_verified 却不跟着变)。⛔ 依赖"数据状态"做安全假设, 而该数据状态
	// 可被用户改写 —— 这是典型的失效形状。所以这里显式检查 email_verified,
	// 不再依赖"查不到"。
	if user == nil || !user.EmailVerified {
		return nil // 防枚举: 不存在 / 未验证 → 同一处置, 不发码
	}

	code, err := verification.GenerateCode()
	if err != nil {
		return err
	}

	data := verification.Data{
		UserID:   user.ID,
		Email:    user.EmailOrEmpty(),
		Code:     code,
		Purpose:  verification.PurposeResetPassword,
		IssuedAt: time.Now(),
	}
	if err := s.verifStore.Set(ctx, user.EmailOrEmpty(), data, s.cfg.ResetPasswordTTL); err != nil {
		return err
	}

	subject, body, err := mailer.RenderResetCode(mailer.TemplateData{
		Username: user.Username,
		Code:     code,
	})
	if err != nil {
		return err
	}

	return s.mailer.Send(ctx, user.EmailOrEmpty(), subject, body)
}

// ResetPassword 验证码式重置: 比对 email→code → 改密 → 删码 → 踢所有 session。
// ResetPassword 凭邮箱验证码重置密码。
//
// 第三方账号走不到这里 —— 它的 email 列是 NULL, GetByEmail 查不到。
// 但仍然显式判一次: 依赖"查不到"是依赖另一处实现的细节, 那处一旦改了
// (比如有人让 GetByEmail 也查 upstream_email), 这里会无声失守。
func (s *userService) ResetPassword(ctx context.Context, email, code, newPwd string) error {
	data, err := s.verifStore.Get(ctx, email)
	if errors.Is(err, verification.ErrNotFound) {
		return ErrInvalidCode
	}
	if err != nil {
		return err
	}
	if data.Purpose != verification.PurposeResetPassword || data.Code != code {
		return ErrInvalidCode
	}

	// ⭐ 验证码校验过了, 但还要确认目标账号确实是密码账号。
	//
	// 正常情况下第三方账号走不到这里 (它的 email 是 NULL, ForgotPassword 的
	// GetByEmail 查不到, 压根发不出验证码)。仍然判一次是因为: 依赖"查不到"
	// 等于依赖另一处实现的细节 —— 那处一旦改了 (比如有人让 GetByEmail 也查
	// upstream_email), 这里会【无声失守】, 而失守的后果是第三方账号被凭空
	// 装上一个密码, 多出一条认证路径。
	user, err := s.userRepo.GetByID(ctx, data.UserID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}
	// ⚠️ 判据从 auth_type 列换成 password_hash IS NULL —— 一个事实一个来源。
	// 纯 OIDC 账号【定义上】就没有口令可改, 而不是"被一个标志位禁止改"。
	if user.IsOIDCOnly() {
		return ErrPasswordOpOnFederated
	}

	hashed, err := password.Hash(newPwd)
	if err != nil {
		return err
	}

	if err := s.userRepo.UpdatePassword(ctx, data.UserID, hashed); err != nil {
		return err
	}

	// 验证码用完即删 (防重放)
	_ = s.verifStore.Delete(ctx, email)

	// 安全: 改密码后 revoke 所有 session (强制重新登录)
	_ = s.sessionRepo.RevokeAllByUserID(ctx, data.UserID)

	return nil
}
