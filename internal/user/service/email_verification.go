// email_verification.go: 邮箱验证流程 (发码 + 校验)。
//
// 从 user_service.go 拆出 —— 该文件曾达 528 行、内含 8 个互不相关的分节。
// 同包同接收者 (*userService), 拆分纯粹是文件组织, 不改变任何行为。
package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/bukahou/geass-v3/pkg/binuuid"
	"time"

	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/verification"
)

// ============ 邮箱验证 ============

func (s *userService) SendVerifyEmail(ctx context.Context, userID binuuid.ID) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}
	if user.Email == nil || *user.Email == "" {
		return ErrEmailNotSet
	}

	token, err := verification.GenerateToken()
	if err != nil {
		return err
	}

	// 存 token → user_id 映射
	data := verification.Data{
		UserID:   userID,
		Email:    user.EmailOrEmpty(),
		Purpose:  verification.PurposeVerifyEmail,
		IssuedAt: time.Now(),
	}
	if err := s.verifStore.Set(ctx, token, data, s.cfg.VerifyEmailTTL); err != nil {
		return err
	}

	// 渲染 + 发邮件
	link := fmt.Sprintf("%s/verify-email?token=%s", s.cfg.FrontendURL, token)
	subject, body, err := mailer.RenderVerifyEmail(mailer.TemplateData{
		Username: user.Username,
		Link:     link,
	})
	if err != nil {
		return err
	}

	return s.mailer.Send(ctx, user.EmailOrEmpty(), subject, body)
}

func (s *userService) VerifyEmail(ctx context.Context, token string) error {
	data, err := s.verifStore.Get(ctx, token)
	if errors.Is(err, verification.ErrNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if data.Purpose != verification.PurposeVerifyEmail {
		return ErrInvalidToken
	}

	if err := s.userRepo.UpdateEmailVerified(ctx, data.UserID, true); err != nil {
		return err
	}

	// 消费后立即删除 (防重放)
	_ = s.verifStore.Delete(ctx, token)
	return nil
}
