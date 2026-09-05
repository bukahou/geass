package service

import (
	"context"
	"errors"

	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/pkg/binuuid"
	"github.com/bukahou/geass-v3/pkg/localauth"
)

// ============ 注册 (批次四 ③: 编排整个在 localauth.RegistrationGuard) ============
//
// 本文件只做类型转换。发码限流 / 防枚举 / 验码 / 泄露评估 / 建号 / 消费的顺序
// 全在模块里, 由穷举单测守住。

func (s *authService) SendRegisterCode(ctx context.Context, input SendRegisterCodeInput) error {
	if s.registration == nil {
		return errors.New("注册守卫未装配")
	}
	return s.registration.SendCode(ctx, localauth.SendCodeRequest{
		Username: input.Username, Email: input.Email, ClientIP: input.ClientIP,
	})
}

func (s *authService) Register(ctx context.Context, input RegisterInput) (*model.User, localauth.PasswordAdvice, error) {
	if s.registration == nil {
		return nil, localauth.PasswordAdvice{}, errors.New("注册守卫未装配")
	}
	out, err := s.registration.Register(ctx, localauth.RegistrationRequest{
		Username: input.Username, Password: input.Password, DisplayName: input.Nickname,
		Email: input.Email, Code: input.Code,
	})
	if err != nil {
		return nil, localauth.PasswordAdvice{}, err
	}
	uid, err := binuuid.Parse(out.UserID)
	if err != nil {
		return nil, localauth.PasswordAdvice{}, err
	}
	user, err := s.userRepo.GetByID(ctx, uid)
	if err != nil {
		return nil, localauth.PasswordAdvice{}, err
	}
	if user == nil {
		return nil, localauth.PasswordAdvice{}, ErrUserNotFound
	}
	return user, out.Advice, nil
}
