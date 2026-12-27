package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 改口令、找回、改邮箱。规则 (核对旧口令、验证码、谁算本人、通知谁) 都在身份内核; 这里做它明说归应用的几件事:
// 挡住第三方账号、给当前设备换新会话。
//
// # 改完之后, 当前设备要换一条新会话, 不能留旧的
//
// 续期会拒绝「建立于改口令之前」的会话: 留着旧的, 本人下一次续期就掉线。所以让内核踢掉全部会话, 再给这台设备建一条新的。
// 新令牌的签发时刻也不能用「现在」: 内核把吊销纪元推到了下一秒, 此刻签出的一出来就算已吊销 (见 DeviceSessions.Start 的 reissueAt)。

// PasswordChangeInput 改口令。用 struct 而不是一串位置参数: 旧口令与新口令写反一次也编译得过。
type PasswordChangeInput struct {
	UserID       binuuid.ID
	Current, New string
}

// CredentialChange 改口令之后的结果。
type CredentialChange struct {
	// Advice 新口令的泄露检查结论 (警告放行, 必须带给前端); 没查过时是 nil 或 Checked 为 false
	Advice *localaccount.PasswordAdvice
	// RevokedSessions 踢掉了几条会话 (含当前这条旧的)
	RevokedSessions int
	// Device 给当前设备换的新会话; nil = 没换成 (口令已经改了), 要重新登录
	Device *StartedSession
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
		UserID: account.UserID(input.UserID.String()), Current: input.Current, New: input.New,
	})
	if err != nil {
		return CredentialChange{}, err
	}
	// 刚核对过口令, 所以认证时刻是现在
	device := s.restartDevice(ctx, input.UserID, repository.SessionOrigin{AuthenticatedAt: time.Now()}, changed.ReissueAt)
	return CredentialChange{Advice: changed.Advice, RevokedSessions: changed.RevokedSessions, Device: device}, nil
}

// RequestEmailChange 改邮箱的第一步: 往新地址发验证码。要这条会话在近期认证过 (内核的窗口), 不够新的回 reauth_required。
func (s *userService) RequestEmailChange(ctx context.Context, userID binuuid.ID, currentSessionID, newEmail string) error {
	if err := s.requireLocal(ctx, userID); err != nil {
		return err
	}
	origin, err := s.originOf(ctx, userID, currentSessionID)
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
	origin, err := s.originOf(ctx, userID, currentSessionID) // 要在会话被踢掉之前读
	if err != nil {
		return EmailChange{}, err
	}
	changed, err := s.local.Identifiers.ConfirmEmailChange(ctx, localaccount.EmailChangeConfirm{UserID: account.UserID(userID.String()), Code: code})
	if err != nil {
		return EmailChange{}, err
	}
	device := s.restartDevice(ctx, userID, origin, changed.ReissueAt)
	return EmailChange{
		CredentialChange: CredentialChange{RevokedSessions: changed.RevokedSessions, Device: device},
		OldAddress:       changed.OldAddress, NewAddress: changed.NewAddress,
	}, nil
}

// ForgotPassword 申请找回。地址有没有账号都成功, 出错的只有与账号无关的几种 (被限、发信没配)。
func (s *userService) ForgotPassword(ctx context.Context, email string) error {
	return s.local.Recovery.Start(ctx, localaccount.RecoveryStart{Address: email})
}

// ResetPassword 凭验证码设新口令; 之前的会话全部踢掉。不顺带登录: 本人用新口令登录。
func (s *userService) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	_, err := s.local.Recovery.Complete(ctx, localaccount.RecoveryCompletion{Address: email, Code: code, NewPassword: newPassword})
	return err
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

// originOf 当前这条会话是怎么登录来的; 认不出时是零值 (= 不知道什么时候认证的, 要先再认证一次)。
func (s *userService) originOf(ctx context.Context, userID binuuid.ID, sessionID string) (repository.SessionOrigin, error) {
	if sessionID == "" {
		return repository.SessionOrigin{}, nil
	}
	origin, _, err := s.sessionRepo.FindOrigin(ctx, userID, sessionID)
	if err != nil {
		return repository.SessionOrigin{}, fmt.Errorf("%w: %w", localaccount.NewError(localaccount.CodeLookupUnavailable, "读取当前会话失败"), err)
	}
	return origin, nil
}

// restartDevice 给当前设备换新会话。没换成不算失败: 该改的已经改了, 说成失败会让人拿旧口令再试一遍。
func (s *userService) restartDevice(ctx context.Context, userID binuuid.ID, origin repository.SessionOrigin, reissueAt time.Time) *StartedSession {
	// ⭐ 脱离取消的 ctx: 会话已经全踢掉了, 客户端这时断开也要把这一步做完
	restartCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	started, err := s.devices.Start(restartCtx, userID, origin, reissueAt)
	if err != nil {
		slog.WarnContext(ctx, "已经改好, 但给当前设备换新会话失败, 要重新登录", "user_id", userID.String(), "err", err)
		return nil
	}
	return started
}
