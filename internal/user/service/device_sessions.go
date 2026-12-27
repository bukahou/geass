package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// DeviceSessions 给一台设备建会话、签访问令牌。登录 (口令与第三方)、改口令与改邮箱之后给当前设备换新会话都走它 ——
// 两种账号同一套会话。
type DeviceSessions struct {
	guard  *localauth.SessionGuard
	users  repository.UserRepository
	tokens *AccessTokens
}

// NewDeviceSessions 构造。
func NewDeviceSessions(guard *localauth.SessionGuard, users repository.UserRepository, tokens *AccessTokens) (*DeviceSessions, error) {
	if guard == nil || users == nil || tokens == nil {
		return nil, errors.New("建会话缺少会话守卫、用户仓储或签令牌的")
	}
	return &DeviceSessions{guard: guard, users: users, tokens: tokens}, nil
}

// StartedSession 刚建好的会话与它的一对令牌。⛔ 令牌只在这里出现一次。
type StartedSession struct {
	User             *model.User
	SessionID        string
	RefreshToken     string
	RefreshExpiresAt time.Time
	AccessToken      string
	AccessExpiresAt  time.Time
}

// Start 给 userID 建一条会话。origin 是这次认证的来历, 记在会话行里; reissueAt 只有改口令、改邮箱之后才给 (内核返回的重签时刻),
// 别处给零值。来源地址与设备名从 ctx 里取 (RequestOrigin)。
//
// 调用前必须已经确认: 用户存在、身份可信。账号现在能不能登录在这里再看一次, 不能的返回 ErrUserBanned; 口令登录的 (origin.Password)
// 口令已经不是核对过的那一份时, 返回 invalid_credentials。
//
// # 次序: 读吊销纪元 → 写会话 → 再读一次账号能不能用、口令还是不是登录时的那一份 → 签令牌
//
// ⛔ 不能换。封禁的次序是「改状态 → 踢掉已有的会话 → 推纪元」, 改口令是「写新口令 → 踢掉已有的会话 → 推纪元」, 与它们并行时:
//   - 对方在再读账号之前改了 → 这里读得到, 收回刚写的会话, 不签;
//   - 在那之后才改 → 会话已经写进去了, 会被它踢掉; 令牌按写会话之前读的纪元签, 早于它推出来的, 同样失效。
func (d *DeviceSessions) Start(ctx context.Context, userID binuuid.ID, origin repository.SessionOrigin, reissueAt time.Time) (*StartedSession, error) {
	epochs := d.tokens.LoadEpochs(ctx, userID)

	from := RequestOriginFrom(ctx)
	refreshToken, session, err := d.guard.Issue(repository.WithSessionOrigin(ctx, origin), localauth.SessionRecord{
		UserID: userID.String(), DeviceInfo: from.deviceName(), ClientIP: from.Address,
	})
	if err != nil {
		return nil, fmt.Errorf("创建 session 失败: %w", err)
	}

	user, signed, err := d.sign(ctx, userID, session.ID, origin.Password, epochs, reissueAt)
	if err != nil {
		d.Discard(ctx, refreshToken, session.ID) // 没有人拿到过这条会话的令牌, 不留着
		return nil, err
	}
	return &StartedSession{
		User: user, SessionID: session.ID, RefreshToken: refreshToken, RefreshExpiresAt: session.ExpiresAt,
		AccessToken: signed.Token, AccessExpiresAt: signed.ExpiresAt,
	}, nil
}

func (d *DeviceSessions) sign(ctx context.Context, userID binuuid.ID, sessionID string, checked *repository.CheckedPassword, epochs SigningEpochs, reissueAt time.Time) (*model.User, *client.SignResult, error) {
	user, err := d.users.GetByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return nil, nil, ErrUserBanned // 刚好在这之间被删掉: 对本人与停用是一回事
	}
	if err != nil {
		return nil, nil, fmt.Errorf("签发前重读账号失败: %w", err)
	}
	if !user.CanSignIn() {
		return nil, nil, ErrUserBanned
	}
	if checked != nil && !checked.IsCurrent(user) {
		slog.InfoContext(ctx, "口令对过之后换掉了, 这次登录不算", "event", string(audit.PasswordStaleCredentialRejected), "reason", "session_start", "user_id", userID.String())
		return nil, nil, localaccount.NewError(localaccount.CodeInvalidCredentials, "凭据无效") // 与口令不对同一个回答
	}
	signed, err := d.tokens.Sign(ctx, user, sessionID, epochs, reissueAt)
	return user, signed, err
}

// Discard 收回一条没有人持有的会话。⭐ 脱离取消的 ctx: 调用方走了, 清理也得做完; 失败只留痕。
func (d *DeviceSessions) Discard(ctx context.Context, refreshToken, sessionID string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := d.guard.Logout(cleanupCtx, refreshToken); err != nil {
		slog.WarnContext(ctx, "收回没有人持有的会话失败", "session_id", sessionID, "err", err)
	}
}
