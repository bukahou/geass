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

// SignInInfo 我用什么登录、能改哪几项。能不能改在这里定, 页面照着显示。
type SignInInfo struct {
	Local bool // 本站账号 (用户名与密码); false = 第三方账号
	// Provider 第三方账号经哪个上游, ProviderName 是它的名字; 本站账号为空
	Provider, ProviderName string
	// Email 本站账号: 自己的邮箱, EmailVerified 说它验证过没有 (没验证的不能用来登录与找回); 第三方账号: 上游给的, 不说验证过没有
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
		out.Email = user.UpstreamEmail
		if out.Provider, err = s.identities.FindProvider(ctx, userID); err != nil {
			return SignInInfo{}, err
		}
		out.ProviderName = providerName(out.Provider)
		return out, nil
	}
	methods, err := s.local.Methods.List(ctx, account.UserID(userID.String()))
	if err != nil {
		return SignInInfo{}, err
	}
	// 改邮箱要先用密码再认证, 所以没有密码的两样都改不了
	hasPassword := slices.ContainsFunc(methods, func(m localaccount.SignInMethod) bool { return m.Kind == localaccount.MethodPassword })
	out.Local, out.Email, out.EmailVerified = true, user.EmailOrEmpty(), user.EmailVerified
	out.CanChangePassword, out.CanChangeEmail = hasPassword, hasPassword
	return out, nil
}
