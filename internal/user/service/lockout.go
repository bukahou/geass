package service

import (
	"context"
	"math"
	"time"

	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/operationlog"
)

// 登录锁定。算不算锁着只问登录守卫用的那一份 Policy, ⛔ 不在这里另写次数阈值与衰减。
//
// 两种锁的后果不同 (见 localauth.Guard.Login): 账号锁着时密码输对仍然能登录, 只挡猜密码的;
// IP 锁着时从那里谁都登不上, 密码对也不行。

const (
	lockoutScanLimit = 2000                 // 一次最多看多少条失败计数, 新的在前
	longestReleaseIn = 400 * 24 * time.Hour // 推解开的时刻时最多往后找多久
)

// AccountLockout 一个锁着的账号。ReleasedAt 为 nil = 不会自己解开。
type AccountLockout struct {
	Account    repository.AccountBrief
	State      localauth.FailureState
	ReleasedAt *time.Time
}

// AddressLockout 一个锁着的 IP。
type AddressLockout struct {
	IP         string
	State      localauth.FailureState
	ReleasedAt *time.Time
}

// Lockouts 现在锁着的。UnknownNames = 锁着、但对不上任何账号的用户名有几个。
type Lockouts struct {
	Accounts     []AccountLockout
	Addresses    []AddressLockout
	UnknownNames int64
}

// releasedAt 没有新的失败的话, 什么时候不再锁着 (精确到秒)。false = 找不到这样的时刻。
// Policy 是纯函数, 往后推时间就能试出来; 前提是锁定只会随时间解开、不会自己再锁上。
func releasedAt(p localauth.Policy, state localauth.FailureState, now time.Time) (time.Time, bool) {
	if !p.Blocked(state, now) {
		return now, true
	}
	locked, free := time.Duration(0), time.Minute
	for p.Blocked(state, now.Add(free)) {
		if locked, free = free, free*2; free > longestReleaseIn {
			return time.Time{}, false
		}
	}
	for free-locked > time.Second {
		if mid := locked + (free-locked)/2; p.Blocked(state, now.Add(mid)) {
			locked = mid
		} else {
			free = mid
		}
	}
	return now.Add(free), true
}

// lockableSince 最后一次失败早于这个时刻的, 次数再多也不可能还锁着, 不用读。
func (s *accountAdmin) lockableSince(now time.Time) time.Time {
	worst := localauth.FailureState{Count: math.MaxInt32, FirstFailAt: now, LastFailAt: now}
	released, ok := releasedAt(s.cfg.LockPolicy, worst, now)
	if !ok {
		return time.Time{}
	}
	return now.Add(-released.Sub(now))
}

func (s *accountAdmin) ListLockouts(ctx context.Context, caller binuuid.ID) (Lockouts, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return Lockouts{}, err
	}
	now := s.now()
	since := s.lockableSince(now)
	accounts, err := s.cfg.Repo.ListAccountFailures(ctx, since, lockoutScanLimit)
	if err != nil {
		return Lockouts{}, err
	}
	addresses, err := s.cfg.Repo.ListAddressFailures(ctx, since, lockoutScanLimit)
	if err != nil {
		return Lockouts{}, err
	}
	var out Lockouts
	for _, row := range accounts {
		if !s.cfg.LockPolicy.Blocked(row.State, now) {
			continue
		}
		if row.Account == nil {
			out.UnknownNames++
			continue
		}
		out.Accounts = append(out.Accounts, AccountLockout{Account: *row.Account, State: row.State, ReleasedAt: s.releaseTime(row.State, now)})
	}
	for _, row := range addresses {
		if s.cfg.LockPolicy.Blocked(row.State, now) {
			out.Addresses = append(out.Addresses, AddressLockout{IP: row.IP, State: row.State, ReleasedAt: s.releaseTime(row.State, now)})
		}
	}
	return out, nil
}

func (s *accountAdmin) releaseTime(state localauth.FailureState, now time.Time) *time.Time {
	if at, ok := releasedAt(s.cfg.LockPolicy, state, now); ok {
		return &at
	}
	return nil
}

// ReleaseAccountLockout 提前解开一个账号的锁定。false = 本来就没锁着, 不动也不记。
func (s *accountAdmin) ReleaseAccountLockout(ctx context.Context, caller, target binuuid.ID) (bool, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return false, err
	}
	// 计数按登录时提交的用户名存, 所以要先知道他的用户名
	account, err := s.cfg.Repo.GetAccount(ctx, target)
	if err != nil {
		return false, err
	}
	if account == nil {
		return false, ErrUserNotFound
	}
	return s.release(ctx, caller, repository.TableFailureAccount, account.Username, operationlog.Target{Type: operationlog.TargetUser, ID: target.String()})
}

// ReleaseAddressLockout 提前解开一个 IP 的锁定。
func (s *accountAdmin) ReleaseAddressLockout(ctx context.Context, caller binuuid.ID, ip string) (bool, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return false, err
	}
	return s.release(ctx, caller, repository.TableFailureIP, ip, operationlog.Target{Type: operationlog.TargetAddress, ID: ip})
}

func (s *accountAdmin) release(ctx context.Context, caller binuuid.ID, table, key string, target operationlog.Target) (bool, error) {
	batch, err := s.cfg.Repo.RunOperation(ctx, caller, operationlog.ActionLockoutRelease, func(tx *repository.AccountTx, batch *operationlog.Batch) error {
		state, err := tx.LockFailure(ctx, table, key)
		if err != nil {
			return err
		}
		batch.At = s.now()
		if !s.cfg.LockPolicy.Blocked(state, batch.At) {
			return nil
		}
		target.Before, target.After = operationlog.LockoutState{Locked: true, Failures: state.Count}, operationlog.LockoutState{}
		batch.Targets = []operationlog.Target{target}
		return tx.ResetFailure(ctx, table, key)
	})
	return len(batch.Targets) > 0, err
}
