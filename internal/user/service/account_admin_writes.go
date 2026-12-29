package service

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/operationlog"
	"github.com/bukahou/geass/pkg/permission"
)

// lockPair 锁住动手的人与要改的账号, 并再确认一次动手的人此刻还是能登录的管理员。
//
// ⚠️ 这一次确认不能用缓存、也不能放在锁之前: 两个管理员同时互相撤权时, 后一个要在这里发现自己已经不是管理员。
func (s *accountAdmin) lockPair(ctx context.Context, tx *repository.AccountTx, caller, target binuuid.ID) (account repository.LockedAccount, found bool, err error) {
	locked, err := tx.LockAccounts(ctx, caller, target)
	if err != nil {
		return account, false, err
	}
	me, ok := locked[caller]
	if !ok || !me.Status.CanLogin() || !me.Permissions.Has(permission.UserManage) {
		return account, false, ErrNotAdmin
	}
	account, found = locked[target]
	return account, found, nil
}

// GrantPermission 给一项权限; 已经有的不动、不记。
//
// ⭐ 给了之后对方就是管理员的 (「管理员」与包含它的「全部权限」), 动手的人要最近认证过: 不然偷到管理员登录的人,
// 可以把自己注册的账号变成管理员, 再用那个刚登录的账号去发设定码, 发设定码前的那道认证就绕过去了。
//
// ⛔ 权限值必须是认识的那几个: 收下打错的值, 它永远不命中任何门禁, 而管理员以为自己给过了。
func (s *accountAdmin) GrantPermission(ctx context.Context, operator Operator, target binuuid.ID, perm string) error {
	if !permission.Known(perm) {
		if err := s.requireAdmin(ctx, operator.ID); err != nil {
			return err
		}
		return ErrInvalidPermission
	}
	if permission.NewSet([]string{perm}).Has(permission.UserManage) {
		if err := s.requireRecentAdmin(ctx, operator); err != nil {
			return err
		}
	}
	return s.changePermission(ctx, operator.ID, target, perm, true)
}

// RevokePermission 收回一项权限; 本来就没有 (或账号不存在) 时成功, 不记。
func (s *accountAdmin) RevokePermission(ctx context.Context, caller, target binuuid.ID, perm string) error {
	return s.changePermission(ctx, caller, target, perm, false)
}

func (s *accountAdmin) changePermission(ctx context.Context, caller, target binuuid.ID, perm string, grant bool) error {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return err
	}
	action := operationlog.ActionPermissionRevoke
	if grant {
		action = operationlog.ActionPermissionGrant
	}
	batch, err := s.cfg.Repo.RunOperation(ctx, caller, action, func(tx *repository.AccountTx, batch *operationlog.Batch) error {
		account, found, err := s.lockPair(ctx, tx, caller, target)
		if err != nil {
			return err
		}
		if !found && grant {
			return ErrUserNotFound
		}
		if blocked := protectPermissions(target == caller, account.Permissions); blocked != nil {
			return blocked
		}
		if _, has := account.Permissions[perm]; has == grant {
			return nil
		}
		batch.At = s.now()
		if grant {
			err = tx.Permissions.Grant(ctx, target, perm, &caller)
		} else {
			err = tx.Permissions.Revoke(ctx, target, perm)
		}
		batch.Targets = userTarget(target, operationlog.PermissionState{Permission: perm, Granted: !grant}, operationlog.PermissionState{Permission: perm, Granted: grant})
		return err
	})
	if err != nil {
		return err
	}
	if len(batch.Targets) > 0 {
		// ⭐ 权限不在令牌里, 失效缓存就是「立刻生效」的全部依据
		s.invalidatePermissions(ctx, target)
		slog.InfoContext(ctx, "审计: 修改用户权限", "event", "user.permission_changed",
			"operator_id", caller.String(), "target_id", target.String(), "permission", perm, "granted", grant)
	}
	return nil
}

func userTarget(id binuuid.ID, before, after any) []operationlog.Target {
	return []operationlog.Target{{Type: operationlog.TargetUser, ID: id.String(), Before: before, After: after}}
}

// SetStatus 改账号状态; 已经是这个状态的不动、不记。改成不能登录的状态时, 让这个人的全部设备退出。
func (s *accountAdmin) SetStatus(ctx context.Context, caller, target binuuid.ID, status string) error {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return err
	}
	to, ok := model.ParseStatus(status)
	if !ok {
		return ErrInvalidStatus
	}
	var from model.Status
	batch, err := s.cfg.Repo.RunOperation(ctx, caller, operationlog.ActionStatusChange, func(tx *repository.AccountTx, batch *operationlog.Batch) error {
		account, found, err := s.lockPair(ctx, tx, caller, target)
		if err != nil {
			return err
		}
		if !found {
			return ErrUserNotFound
		}
		if blocked := protectStatus(target == caller, account.Permissions, to); blocked != nil {
			return blocked
		}
		if from = account.Status; from == to {
			return nil
		}
		batch.At = s.now()
		batch.Targets = userTarget(target, operationlog.StatusState{Status: from.String()}, operationlog.StatusState{Status: to.String()})
		return tx.Users.UpdateStatus(ctx, target, to)
	})
	if err != nil {
		return err
	}
	if len(batch.Targets) > 0 {
		slog.InfoContext(ctx, "审计: 修改用户状态",
			"event", "user.status_changed", "operator_id", caller.String(), "target_id", target.String(),
			"from", from.String(), "to", to.String())
	}
	// ⭐ 判据与登录、续期同一个 (CanLogin): 任何不能登录的状态都要让已有的设备退出, ⛔ 不是只在 banned 时。
	// 本来就封着的再封一次也走到这里: 上一次可能没退干净。
	if !to.CanLogin() {
		// ⚠️ 失败不中断: 状态已经改了, 续期时也会拦下
		s.kickOut(ctx, caller, target, "status_"+to.String())
	}
	return nil
}

// kickOut 踢掉一个人的全部会话并推进吊销纪元, 让已经发出去的访问令牌立刻失效。返回 false = 没启用吊销纪元或没做成,
// 那些令牌要等到期。必须在改状态、改会话的事务提交之后调; 重复踢没有副作用。
//
// ⛔ 纪元推到哪一刻由内核定, 不在这里算: 令牌的签发时刻只到秒, 同一秒里推两次要再晚一秒, 夹在中间签的才会失效。
func (s *accountAdmin) kickOut(ctx context.Context, caller, target binuuid.ID, reason string) bool {
	// ⭐ 脱离取消的 ctx: 状态已经改了, 管理员这时关掉页面也要踢完
	kickCtx, cancel := context.WithTimeout(context.WithoutCancel(audit.WithActor(ctx, account.UserID(caller.String()))), 10*time.Second)
	defer cancel()
	if _, err := s.cfg.Kernel.RevokeSessions(kickCtx, account.UserID(target.String()), reason); err != nil {
		slog.WarnContext(ctx, "踢掉会话或推进吊销纪元失败, 已发出的访问令牌可能要等到期才失效",
			"event", string(audit.SessionRevocationWriteFailed), "user_id", target.String(), "reason", reason, "err", err)
		return false
	}
	return s.cfg.RevokesAccess
}

// RevokeDevice 让一台设备退出: 它续不了期, 手里的访问令牌最多还能用 AccessMinutes 分钟 (与用户自己退出别的设备相同)。
func (s *accountAdmin) RevokeDevice(ctx context.Context, caller, target binuuid.ID, sessionID int64, currentSessionID string) error {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return err
	}
	id := strconv.FormatInt(sessionID, 10)
	if target == caller && id == currentSessionID {
		return &ProtectedError{Reason: ProtectedSelf}
	}
	_, err := s.cfg.Repo.RunOperation(ctx, caller, operationlog.ActionDeviceRevoke, func(tx *repository.AccountTx, batch *operationlog.Batch) error {
		devices, err := tx.LockDevices(ctx, target)
		if err != nil {
			return err
		}
		batch.At = s.now()
		for _, d := range devices {
			if d.ID == sessionID {
				batch.Targets = userTarget(target, operationlog.DevicesState{Name: d.Name, Count: 1}, operationlog.DevicesState{Name: d.Name})
				return tx.Sessions.RevokeByID(ctx, target.String(), id)
			}
		}
		return ErrDeviceNotFound
	})
	return err
}

// RevokeDevices 让一个账号的全部设备退出, 并让已经发出去的访问令牌失效。自己的不能在这里全部退出。
func (s *accountAdmin) RevokeDevices(ctx context.Context, caller, target binuuid.ID) (DevicesRevoked, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return DevicesRevoked{}, err
	}
	if target == caller {
		return DevicesRevoked{}, &ProtectedError{Reason: ProtectedSelf}
	}
	var out DevicesRevoked
	_, err := s.cfg.Repo.RunOperation(ctx, caller, operationlog.ActionDeviceRevokeAll, func(tx *repository.AccountTx, batch *operationlog.Batch) error {
		devices, err := tx.LockDevices(ctx, target)
		if err != nil {
			return err
		}
		batch.At = s.now()
		if out.Count = int32(len(devices)); out.Count == 0 {
			return nil
		}
		batch.Targets = userTarget(target, operationlog.DevicesState{Count: len(devices)}, operationlog.DevicesState{})
		_, err = tx.Sessions.RevokeAllByUser(ctx, target.String())
		return err
	})
	if err != nil {
		return DevicesRevoked{}, err
	}
	out.AtOnce = s.kickOut(ctx, caller, target, "admin_sign_out_all")
	return out, nil
}
