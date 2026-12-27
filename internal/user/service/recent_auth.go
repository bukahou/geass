package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// RecentAuth 「这条会话最近认证过没有」。做敏感的事 (改邮箱, 管理员建号与发设定码) 之前要: 登录被人偷走时, 光有令牌做不了这些。
//
// 认证时刻记在服务端的会话行里 (登录、近期认证时写), ⛔ 不听客户端说。窗口就是身份内核改邮箱时用的那一个。
type RecentAuth struct {
	sessions repository.SessionRepository
	window   time.Duration
	now      func() time.Time
}

// NewRecentAuth 构造; window 取自内核生效的策略。
func NewRecentAuth(sessions repository.SessionRepository, policy localaccount.Policy) (*RecentAuth, error) {
	if sessions == nil || policy.ReauthWindow <= 0 {
		return nil, errors.New("近期认证缺少会话仓储或窗口")
	}
	return &RecentAuth{sessions: sessions, window: policy.ReauthWindow, now: time.Now}, nil
}

// ReauthMethod 一个账号怎么再认证一次。
type ReauthMethod int

const (
	ReauthPassword   ReauthMethod = iota + 1 // 再输一次密码
	ReauthThirdParty                         // 再走一次第三方登录
)

func reauthMethodOf(kind model.AccountKind) ReauthMethod {
	if kind == model.KindThirdParty {
		return ReauthThirdParty
	}
	return ReauthPassword
}

// ReauthRequiredError 登录太久了, 要先再认证一次。对外的码与内核的 reauth_required 是同一个。
type ReauthRequiredError struct{ Method ReauthMethod }

func (e *ReauthRequiredError) Error() string { return "登录太久了, 要先再认证一次" }

func (e *ReauthRequiredError) Unwrap() error {
	return localaccount.NewError(localaccount.CodeReauthRequired, e.Error())
}

// clockSkew 认证时刻允许比现在晚多少 (几台机器的时钟差), 与内核判的一样。
const clockSkew = time.Minute

// validUntil 认证时刻是 at 的会话, 到什么时候要再认证; 零值 = 现在就要 (含不知道什么时候认证的)。
func (r *RecentAuth) validUntil(at time.Time) time.Time {
	now := r.now()
	if at.IsZero() || now.Sub(at) > r.window || at.Sub(now) > clockSkew {
		return time.Time{}
	}
	return at.Add(r.window)
}

// Require 这条会话最近认证过才放行, 否则返回 *ReauthRequiredError; kind 是动手的人的账号种类。
func (r *RecentAuth) Require(ctx context.Context, userID binuuid.ID, sessionID string, kind model.AccountKind) error {
	origin, err := r.originOf(ctx, userID, sessionID)
	if err != nil {
		return err
	}
	if r.validUntil(origin.AuthenticatedAt).IsZero() {
		return &ReauthRequiredError{Method: reauthMethodOf(kind)}
	}
	return nil
}

// originOf 当前这条会话是怎么登录来的; 认不出时是零值 (= 不知道什么时候认证的, 要先再认证一次)。
func (r *RecentAuth) originOf(ctx context.Context, userID binuuid.ID, sessionID string) (repository.SessionOrigin, error) {
	if sessionID == "" {
		return repository.SessionOrigin{}, nil
	}
	origin, _, err := r.sessions.FindOrigin(ctx, userID, sessionID)
	if err != nil {
		return repository.SessionOrigin{}, fmt.Errorf("%w: %w", localaccount.NewError(localaccount.CodeLookupUnavailable, "读取当前会话失败"), err)
	}
	return origin, nil
}

// markDone 把新的认证时刻写回这条会话。会话已经不在登录中 (在别处退出了, 或手里的令牌没有会话编号) 时返回 ErrNoCurrentSession。
func (r *RecentAuth) markDone(ctx context.Context, userID binuuid.ID, sessionID string, at time.Time) error {
	marked, err := r.sessions.MarkAuthenticated(ctx, userID, sessionID, at)
	if err != nil {
		return fmt.Errorf("%w: %w", localaccount.NewError(localaccount.CodeLookupUnavailable, "写回认证时刻失败"), err)
	}
	if !marked {
		return ErrNoCurrentSession
	}
	return nil
}
