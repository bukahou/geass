package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// SignInInfo 我能改哪几项、近期认证还有没有效。能不能改在这里定, 页面照着显示。第三方账号的密码与邮箱都在上游那边, 两样都改不了。
type SignInInfo struct {
	// Email 本站账号自己的邮箱, EmailVerified 说它验证过没有 (没验证的不能用来登录、找回、改密码)
	Email                             string
	EmailVerified                     bool
	CanChangePassword, CanChangeEmail bool
	ReauthMethod                      ReauthMethod
	// ReauthValidUntil 这条会话的近期认证到什么时候; 零值 = 现在要先再认证一次
	ReauthValidUntil time.Time
	// ReauthWindow 认证一次管多久
	ReauthWindow time.Duration
}

// providerNames 上游的名字, 显示用。
var providerNames = map[string]string{"google": "Google", model.ProviderAkasha: "akasha", "": "第三方"}

// providerName 没列的原样给; 空 = 说不出是哪家 (没有身份行)。
func providerName(provider string) string {
	if name, listed := providerNames[provider]; listed {
		return name
	}
	return provider
}

func (s *userService) GetSignIn(ctx context.Context, userID binuuid.ID, sessionID string) (SignInInfo, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return SignInInfo{}, fmt.Errorf("读取账号: %w", err)
	}
	origin, err := s.recent.originOf(ctx, userID, sessionID)
	if err != nil {
		return SignInInfo{}, err
	}
	out := SignInInfo{ReauthMethod: reauthMethodOf(user.Kind), ReauthValidUntil: s.recent.validUntil(origin.AuthenticatedAt), ReauthWindow: s.recent.window}
	if user.Kind == model.KindThirdParty {
		return out, nil
	}
	hasPassword, err := s.hasPassword(ctx, userID)
	if err != nil {
		return SignInInfo{}, err
	}
	out.Email, out.EmailVerified = user.EmailOrEmpty(), user.EmailVerified
	out.CanChangePassword = hasPassword && verifiedEmailOf(user) != ""
	out.CanChangeEmail = hasPassword // 改邮箱要先用密码再认证
	return out, nil
}

// hasPassword 这个本站账号设过密码没有 (后台建的, 要等本人凭设定码设)。
func (s *userService) hasPassword(ctx context.Context, userID binuuid.ID) (bool, error) {
	methods, err := s.local.Methods.List(ctx, account.UserID(userID.String()))
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(methods, func(m localaccount.SignInMethod) bool { return m.Kind == localaccount.MethodPassword }), nil
}

// verifiedEmailOf 验证过的邮箱; 没有时为空。
func verifiedEmailOf(user *model.User) string {
	if !user.EmailVerified {
		return ""
	}
	return user.EmailOrEmpty()
}
