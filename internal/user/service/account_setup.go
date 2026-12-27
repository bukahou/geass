package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/operationlog"
)

// 后台建号、发设定码 (重置密码)。管理员不替别人定密码: 他只经手一次性的设定码, 由本人凭「登录名 + 码」自己设。
//
// ⭐ 拿到设定码的人就能登录那个账号, 所以比别的后台操作多两道: 动手的人最近认证过 (他的登录被偷走时, 光有令牌做不了),
// 而且能发给谁与能封禁谁是同一套判据 (account_protection.go)。
// ⛔ 码只在返回值里出现一次, 不进日志、操作记录。

// Operator 动手的管理员与他正在用的这条会话。
type Operator struct {
	ID        binuuid.ID
	SessionID string
}

// NewAccount 管理员新建的账号。
type NewAccount struct {
	Username, Name, Email string
	// EmailVerified 管理员确认这个邮箱属于本人
	EmailVerified bool
}

// SetupCode 一次性的设定码。
type SetupCode struct {
	Username  string // 本人设口令时要填的登录名
	Code      string
	ExpiresAt time.Time
}

// AccountCreated 建好的账号。
type AccountCreated struct {
	Account repository.AccountBrief
	// SetupCode nil = 账号建好了, 但码没发出来, 要再发一次
	SetupCode *SetupCode
}

// SetupCodeIssued 发出去的设定码。
type SetupCodeIssued struct {
	SetupCode
	// Revoked 怀疑被盗时踢掉的设备; 没选这一项时是 nil
	Revoked *DevicesRevoked
}

// requireRecentAdmin 动手的人是管理员, 而且最近认证过。
func (s *accountAdmin) requireRecentAdmin(ctx context.Context, operator Operator) error {
	if err := s.requireAdmin(ctx, operator.ID); err != nil {
		return err
	}
	me, err := s.cfg.Users.GetByID(ctx, operator.ID)
	if errors.Is(err, ErrUserNotFound) {
		return ErrNotAdmin
	}
	if err != nil {
		return fmt.Errorf("读取动手的管理员: %w", err)
	}
	return s.cfg.Recent.Require(ctx, operator.ID, operator.SessionID, me.Kind)
}

// CreateAccount 建一个本站账号, 并发出它的设定码。
func (s *accountAdmin) CreateAccount(ctx context.Context, operator Operator, input NewAccount) (AccountCreated, error) {
	if err := s.requireRecentAdmin(ctx, operator); err != nil {
		return AccountCreated{}, err
	}
	// 内核看不见第三方账号, 自己先查 (两种账号、软删的都算); 之后还有唯一约束兜底
	username := strings.TrimSpace(input.Username)
	taken, err := s.cfg.Users.ExistsByUsername(ctx, username)
	if err != nil {
		return AccountCreated{}, fmt.Errorf("查询用户名: %w", err)
	}
	if taken {
		return AccountCreated{}, localaccount.NewError(localaccount.CodeUsernameTaken, "用户名已被占用")
	}
	id, err := s.cfg.Kernel.CreateAccount(audit.WithActor(ctx, account.UserID(operator.ID.String())), localaccount.AdminCreate{
		Username: username, Email: strings.TrimSpace(input.Email), EmailVerified: input.EmailVerified, Name: strings.TrimSpace(input.Name),
		// 操作记录与用户行在同一个事务里写, 在那里再确认一次动手的人还是管理员
		AppData: repository.CreatedByAdmin{Actor: operator.ID, Confirm: func(ctx context.Context, tx *repository.AccountTx) error {
			_, _, err := s.lockPair(ctx, tx, operator.ID, operator.ID)
			return err
		}},
	})
	if err != nil {
		return AccountCreated{}, err
	}
	target, err := binuuid.Parse(string(id))
	if err != nil {
		return AccountCreated{}, fmt.Errorf("新账号的编号不合法: %w", err)
	}
	row, err := s.cfg.Repo.GetAccount(ctx, target)
	if err != nil {
		return AccountCreated{}, err
	}
	if row == nil {
		return AccountCreated{}, errors.New("刚建好的账号读不到")
	}
	out := AccountCreated{Account: row.AccountBrief}
	// ⚠️ 码没发出来不算建号失败: 账号已经在了, 说成失败会让人用同一个用户名再建一次
	if issued, err := s.IssueSetupCode(ctx, operator, target, false); err != nil {
		slog.WarnContext(ctx, "账号建好了, 但设定码没发出来, 要再发一次", "target_id", target.String(), "err", err)
	} else {
		out.SetupCode = &issued.SetupCode
	}
	return out, nil
}

// IssueSetupCode 给一个本站账号发设定码; 设过口令的就是重置。之前发过、还没用的作废。
//
// suspectedCompromise 怀疑密码被盗: 旧口令立刻作废、全部设备退出。不选的话旧口令在码被用掉之前仍然有效 ——
// 知道它的人自己改一次密码, 这个码就用不了了。
func (s *accountAdmin) IssueSetupCode(ctx context.Context, operator Operator, target binuuid.ID, suspectedCompromise bool) (SetupCodeIssued, error) {
	if err := s.requireRecentAdmin(ctx, operator); err != nil {
		return SetupCodeIssued{}, err
	}
	// 先写操作记录、再发码: 发码在内核里做, 放不进这个事务; 倒过来的话, 发了却没记上时, 就没人知道是谁发的
	_, err := s.cfg.Repo.RunOperation(ctx, operator.ID, operationlog.ActionSetupCodeIssue, func(tx *repository.AccountTx, batch *operationlog.Batch) error {
		locked, found, err := s.lockPair(ctx, tx, operator.ID, target)
		switch {
		case err != nil:
			return err
		case !found:
			return ErrUserNotFound
		}
		if blocked := protectSetupCode(target == operator.ID, locked.Permissions); blocked != nil {
			return blocked
		}
		if locked.Kind != model.KindLocal {
			return localaccount.NewError(localaccount.CodeMethodNotAllowed, "第三方账号没有口令")
		}
		if !locked.Status.CanLogin() {
			return localaccount.NewError(localaccount.CodeAccountDisabled, "账号不能登录")
		}
		batch.At = s.now()
		batch.Targets = userTarget(target, operationlog.SetupCodeState{}, operationlog.SetupCodeState{Issued: true, Revoked: suspectedCompromise})
		return nil
	})
	if err != nil {
		return SetupCodeIssued{}, err
	}

	// ⭐ 脱离取消的 ctx: 记录已经写了, 管理员这时关掉页面也要做完
	issueCtx, cancel := context.WithTimeout(context.WithoutCancel(audit.WithActor(ctx, account.UserID(operator.ID.String()))), 10*time.Second)
	defer cancel()
	code, err := s.cfg.Kernel.IssueSetupCode(issueCtx, localaccount.SetupRequest{
		UserID: account.UserID(target.String()), Reason: localaccount.SetupInvite, // 已经有口令的, 内核按重置处理
		Delivery: localaccount.SetupReturn, RevokeNow: suspectedCompromise,
	})
	if err != nil {
		failed := userTarget(target, operationlog.SetupCodeState{}, operationlog.SetupCodeState{Revoked: suspectedCompromise})
		return SetupCodeIssued{}, errors.Join(fmt.Errorf("发设定码失败: %w", err),
			s.cfg.Repo.RecordOperation(issueCtx, operator.ID, operationlog.ActionSetupCodeIssue, s.now(), failed...))
	}
	out := SetupCodeIssued{SetupCode: SetupCode{Username: code.Identifier, Code: code.Code, ExpiresAt: code.ExpiresAt}}
	if suspectedCompromise {
		// 内核已经踢过一遍, 但没踢成时只发事件、不报错。再踢一次 (没有副作用), 才说得准是不是真的都退出了
		out.Revoked = &DevicesRevoked{Count: int32(code.RevokedSessions), AtOnce: s.kickOut(issueCtx, operator.ID, target, "setup_revoke_now")}
	}
	return out, nil
}
