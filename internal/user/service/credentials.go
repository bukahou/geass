package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 改口令、找回、改邮箱、近期认证。规则 (核对口令、验证码、谁算本人、通知谁) 都在身份内核; 这里做它明说归应用的几件事:
// 挡住第三方账号、会话、认证时刻存在哪。
//
// # 改完之后, 当前设备要换一条新会话, 不能留旧的
//
// 续期会拒绝「建立于改口令之前」的会话: 留着旧的, 本人下一次续期就掉线。所以让内核踢掉全部会话, 再给这台设备建一条新的。
// 新令牌的签发时刻也不能用「现在」: 内核把吊销纪元推到了下一秒, 此刻签出的一出来就算已吊销 (见 DeviceSessions.Start 的 reissueAt)。

// PasswordChangeInput 改口令。用 struct 而不是一串位置参数: 旧口令与新口令写反一次也编译得过。
type PasswordChangeInput struct {
	UserID       binuuid.ID
	Current, New string
	Device       localaccount.DeviceCredentials
}

// PasswordResetInput 找回的第二步: 凭 Address + Code, 或凭信里链接带的串 Link, 二选一。
type PasswordResetInput struct {
	Address, Code string
	Link          localaccount.RecoveryLinkToken
	New           string
	Device        localaccount.DeviceCredentials
}

// ReauthInput 已登录的人再交一次口令。
type ReauthInput struct {
	UserID    binuuid.ID
	SessionID string
	Password  string
	Device    localaccount.DeviceCredentials
}

// CredentialChange 改口令之后的结果。
type CredentialChange struct {
	// Advice 新口令的泄露检查结论 (警告放行, 必须带给前端); 没查过时是 nil 或 Checked 为 false
	Advice *localaccount.PasswordAdvice
	// RevokedSessions 踢掉了几条会话 (含当前这条旧的)
	RevokedSessions int
	// Login 给当前设备换的新会话; nil = 没换成 (该改的已经改了), 要重新登录
	Login *LoginResult
}

// EmailChange 改邮箱之后的结果。
type EmailChange struct {
	CredentialChange
	OldAddress, NewAddress string
}

// ChangePassword 改口令: 核对旧的 → 写新的 → 踢掉全部会话 → 给当前设备换新会话。
func (s *userService) ChangePassword(ctx context.Context, input PasswordChangeInput) (CredentialChange, error) {
	if err := s.requireLocal(ctx, input.UserID); err != nil {
		return CredentialChange{}, err
	}
	changed, err := s.local.Password.Change(ctx, localaccount.PasswordChange{
		UserID: account.UserID(input.UserID.String()), Current: input.Current, New: input.New, Device: input.Device,
	})
	if err != nil {
		return CredentialChange{}, err
	}
	// 刚核对过口令, 所以认证时刻是现在
	login := s.signIns.Restart(ctx, input.UserID, repository.SessionOrigin{AuthenticatedAt: time.Now()}, changed.ReissueAt)
	if login != nil {
		login.Device = changed.Device
	}
	return CredentialChange{Advice: changed.Advice, RevokedSessions: changed.RevokedSessions, Login: login}, nil
}

// RequestEmailChange 改邮箱的第一步: 往新地址发验证码。要这条会话在近期认证过 (内核的窗口), 不够新的回 reauth_required。
func (s *userService) RequestEmailChange(ctx context.Context, userID binuuid.ID, currentSessionID, newEmail string) error {
	if err := s.requireLocal(ctx, userID); err != nil {
		return err
	}
	origin, err := s.recent.originOf(ctx, userID, currentSessionID)
	if err != nil {
		return err
	}
	return s.local.Identifiers.StartEmailChange(ctx, localaccount.Authentication{
		UserID: account.UserID(userID.String()), At: origin.AuthenticatedAt,
		Methods: []localaccount.MethodKind{localaccount.MethodPassword}, Level: localaccount.AssuranceAAL1,
	}, newEmail)
}

// ConfirmEmailChange 改邮箱的第二步: 验码 → 写入 → 踢掉全部会话 → 给当前设备换新会话 (认证时刻照旧, 这一步没有再核对口令)。
func (s *userService) ConfirmEmailChange(ctx context.Context, userID binuuid.ID, currentSessionID, code string) (EmailChange, error) {
	if err := s.requireLocal(ctx, userID); err != nil {
		return EmailChange{}, err
	}
	origin, err := s.recent.originOf(ctx, userID, currentSessionID) // 要在会话被踢掉之前读
	if err != nil {
		return EmailChange{}, err
	}
	changed, err := s.local.Identifiers.ConfirmEmailChange(ctx, localaccount.EmailChangeConfirm{UserID: account.UserID(userID.String()), Code: code})
	if err != nil {
		return EmailChange{}, err
	}
	return EmailChange{
		CredentialChange: CredentialChange{
			RevokedSessions: changed.RevokedSessions, Login: s.signIns.Restart(ctx, userID, origin, changed.ReissueAt),
		},
		OldAddress: changed.OldAddress, NewAddress: changed.NewAddress,
	}, nil
}

// Reauthenticate 近期认证: 核对一次口令, 通过之后把认证时刻写回这条会话。⛔ 不签新令牌、不换会话。返回到什么时候要再认证。
//
// ⭐ 每次都真的核对: 交给内核的「现在的认证结果」只填是谁、不填时刻 —— 填了的话, 登录还新时内核直接算完成, 填错口令也成功。
func (s *userService) Reauthenticate(ctx context.Context, input ReauthInput) (time.Time, error) {
	if err := s.requireLocal(ctx, input.UserID); err != nil {
		return time.Time{}, err
	}
	step, err := s.local.StepUp.Begin(ctx, localaccount.StepUpRequest{
		Current: localaccount.Authentication{UserID: account.UserID(input.UserID.String())},
	})
	if err != nil {
		return time.Time{}, err
	}
	step, err = s.local.StepUp.WithPassword(ctx, localaccount.PasswordStepUp{Flow: step.Flow, Password: input.Password, Device: input.Device})
	if err != nil {
		return time.Time{}, err
	}
	auth, err := finished(ctx, step)
	if err != nil {
		return time.Time{}, err
	}
	if err := s.recent.markDone(ctx, input.UserID, input.SessionID, auth.At); err != nil {
		return time.Time{}, err
	}
	return s.recent.validUntil(auth.At), nil
}

// ForgotPassword 申请找回。地址有没有账号都成功, 出错的只有与账号无关的几种 (被限、发信没配)。
func (s *userService) ForgotPassword(ctx context.Context, email string, device localaccount.DeviceCredentials) error {
	return s.local.Recovery.Start(WithRecoveryMail(ctx), localaccount.RecoveryStart{Address: email, Device: device})
}

// ResetPassword 凭验证码或链接设新口令; 之前的会话全部踢掉, 接着登录这台设备。
func (s *userService) ResetPassword(ctx context.Context, input PasswordResetInput) (PasswordSet, error) {
	byCode, byLink := input.Address != "" || input.Code != "", input.Link != ""
	if byCode == byLink {
		return PasswordSet{}, localaccount.NewError(localaccount.CodeInvalidRequest, "凭邮箱与验证码, 或凭信里的链接, 要正好给一种")
	}
	step, err := s.local.Recovery.Complete(ctx, localaccount.RecoveryCompletion{
		Address: input.Address, Code: input.Code, Link: input.Link, NewPassword: input.New, Device: input.Device,
	})
	if err != nil {
		return PasswordSet{}, err
	}
	return s.signIns.FinishAfterPassword(ctx, step), nil
}

// requireLocal 第三方账号没有口令, 它的邮箱是上游的: 直接说不能这样做。不拦的话, 内核看不见这个账号, 会说「旧口令不对」。
func (s *userService) requireLocal(ctx context.Context, userID binuuid.ID) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("%w: %w", localaccount.NewError(localaccount.CodeLookupUnavailable, "读取账号失败"), err)
	}
	if user.Kind != model.KindLocal {
		return localaccount.NewError(localaccount.CodeMethodNotAllowed, "第三方账号没有口令与本站验证过的邮箱")
	}
	return nil
}
