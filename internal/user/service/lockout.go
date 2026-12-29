package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/clientsource"
	"github.com/bukahou/geass/pkg/operationlog"
)

// 登录锁定。算不算锁着、到什么时候, 只问登录用的那一份规则 (ThrottleRules.Hold), ⛔ 不在这里另写次数阈值与衰减,
// 也不能只看次数: 衰减完的计数要一两天后才清掉。
//
// 两种锁都是「口令对了也登不上」: 账号锁着时谁都登不进这个账号, 来源锁着时从那里谁都登不上。

const lockoutScanLimit = 2000 // 一次最多看多少条失败计数, 新的在前

// Lockout 一处锁定现在的样子。
type Lockout struct {
	// Failures 还没衰减掉的失败次数
	Failures int
	// LastFailedAt 最近一次输错的时刻, 最多早一个衰减间隔 (几分钟): 计数只记到这个精度
	LastFailedAt time.Time
	// ReleasedAt 之后没有新的失败的话, 这时自动解开
	ReleasedAt time.Time
}

// AccountLockout 一个锁着的账号。
type AccountLockout struct {
	Account repository.AccountBrief
	Lockout
}

// AddressLockout 一个锁着的来源; Address 就是计数的键 (见 pkg/clientsource.KeyOf), 解锁时原样交回来。
type AddressLockout struct {
	Address string
	Lockout
}

// Lockouts 现在锁着的。UnknownNames = 锁着、但对不上任何账号的登录名有几个 (只给个数: 可能是误填的口令)。
type Lockouts struct {
	Accounts     []AccountLockout
	Addresses    []AddressLockout
	UnknownNames int64
}

// lockableSince 计数的起点早于这个时刻的, 次数再多也已经解开了, 不用读。
func (s *accountAdmin) lockableSince(now time.Time) time.Time {
	return now.Add(-s.cfg.LockRules.MaxLockout)
}

// lockoutOf 这个计数现在锁着没有。
func (s *accountAdmin) lockoutOf(dim localaccount.CounterDimension, state localaccount.CounterState, now time.Time) (Lockout, bool) {
	hold := s.cfg.LockRules.Hold(dim, state, now)
	if hold.LockedUntil.IsZero() {
		return Lockout{}, false
	}
	return Lockout{Failures: state.Count, LastFailedAt: state.DecayFrom, ReleasedAt: hold.LockedUntil}, true
}

// merge 同一个人的几条锁定 (用户名的几种写法、邮箱) 合成一条: 要等最晚的那条解开才登得进。
func (l Lockout) merge(other Lockout) Lockout {
	if other.ReleasedAt.After(l.ReleasedAt) {
		l.ReleasedAt = other.ReleasedAt
	}
	if other.LastFailedAt.After(l.LastFailedAt) {
		l.LastFailedAt = other.LastFailedAt
	}
	l.Failures = max(l.Failures, other.Failures) // 同一次失败在几条上各记一次, 不能相加
	return l
}

func (s *accountAdmin) ListLockouts(ctx context.Context, caller binuuid.ID) (Lockouts, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return Lockouts{}, err
	}
	now := s.now()
	since := s.lockableSince(now)
	accounts, err := s.cfg.Repo.ListAccountCounters(ctx, since, binuuid.Nil, lockoutScanLimit)
	if err != nil {
		return Lockouts{}, err
	}
	sources, err := s.cfg.Repo.ListSourceCounters(ctx, since, lockoutScanLimit)
	if err != nil {
		return Lockouts{}, err
	}
	var out Lockouts
	at := map[binuuid.ID]int{}
	for _, row := range accounts {
		lockout, locked := s.lockoutOf(localaccount.CounterLoginAccount, row.State, now)
		if !locked {
			continue
		}
		if row.Account == nil {
			out.UnknownNames++
			continue
		}
		if i, seen := at[row.Account.ID]; seen {
			out.Accounts[i].Lockout = out.Accounts[i].merge(lockout)
			continue
		}
		at[row.Account.ID] = len(out.Accounts)
		out.Accounts = append(out.Accounts, AccountLockout{Account: *row.Account, Lockout: lockout})
	}
	slices.SortStableFunc(out.Accounts, func(a, b AccountLockout) int { return b.LastFailedAt.Compare(a.LastFailedAt) })
	for _, row := range sources {
		if lockout, locked := s.lockoutOf(localaccount.CounterLoginSource, row.State, now); locked {
			out.Addresses = append(out.Addresses, AddressLockout{Address: row.Key, Lockout: lockout})
		}
	}
	return out, nil
}

// ReleaseAccountLockout 提前解开一个账号的锁定。false = 本来就没锁着, 不动也不记。
func (s *accountAdmin) ReleaseAccountLockout(ctx context.Context, caller, target binuuid.ID) (bool, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return false, err
	}
	account, err := s.cfg.Repo.GetAccount(ctx, target)
	if err != nil {
		return false, err
	}
	if account == nil {
		return false, ErrUserNotFound
	}
	now := s.now()
	counters, err := s.cfg.Repo.ListAccountCounters(ctx, s.lockableSince(now), target, lockoutScanLimit)
	if err != nil {
		return false, err
	}
	var held Lockout
	var locked bool
	for _, row := range counters {
		if lockout, ok := s.lockoutOf(localaccount.CounterLoginAccount, row.State, now); ok {
			held, locked = held.merge(lockout), true
		}
	}
	if !locked {
		return false, nil
	}
	return true, s.release(ctx, caller, operationlog.Target{Type: operationlog.TargetUser, ID: target.String()}, held, func(ctx context.Context) error {
		if err := s.cfg.Kernel.Unlock(ctx, localaccount.Identifier{Kind: localaccount.IdentifierUsername, Value: account.Username}); err != nil {
			return err
		}
		// 内核清的是账号存着的写法与它的折叠; 别人换着大小写提交的那些原文另有计数, 也一起清
		for _, row := range counters {
			if err := s.cfg.Counters.ResetCounter(ctx, localaccount.CounterLoginAccount, row.Key); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReleaseAddressLockout 提前解开一个来源的锁定。
func (s *accountAdmin) ReleaseAddressLockout(ctx context.Context, caller binuuid.ID, address string) (bool, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return false, err
	}
	key := clientsource.KeyOf(address)
	if key == "" {
		return false, nil
	}
	state, err := s.cfg.Counters.PeekCounter(ctx, localaccount.CounterLoginSource, key)
	if err != nil {
		return false, fmt.Errorf("读来源的登录失败计数: %w", err)
	}
	held, locked := s.lockoutOf(localaccount.CounterLoginSource, state, s.now())
	if !locked {
		return false, nil
	}
	return true, s.release(ctx, caller, operationlog.Target{Type: operationlog.TargetAddress, ID: key}, held, func(ctx context.Context) error {
		if err := s.cfg.Counters.ResetCounter(ctx, localaccount.CounterLoginSource, key); err != nil {
			return err
		}
		// 内核没有解锁来源的方法, 直接清它的计数, 所以也不发事件
		slog.InfoContext(ctx, "审计: 解开了一个来源的登录锁定", "event", string(audit.AccountUnlocked), "actor", caller.String(), "source", key)
		return nil
	})
}

// release 先写操作记录、再解锁; 没解成时把失败也记上 —— 解锁在内核里做, 放不进记录的那个事务。
// 倒过来的话, 解开了却没记上时, 就没人知道是谁解的。
func (s *accountAdmin) release(ctx context.Context, caller binuuid.ID, target operationlog.Target, held Lockout, unlock func(context.Context) error) error {
	locked := operationlog.LockoutState{Locked: true, Failures: held.Failures}
	target.Before, target.After = locked, operationlog.LockoutState{}
	if err := s.cfg.Repo.RecordOperation(ctx, caller, operationlog.ActionLockoutRelease, s.now(), target); err != nil {
		return err
	}
	unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(audit.WithActor(ctx, account.UserID(caller.String()))), 10*time.Second)
	defer cancel()
	err := unlock(unlockCtx)
	if err == nil {
		return nil
	}
	target.After = locked
	return errors.Join(fmt.Errorf("解开登录锁定失败: %w", err),
		s.cfg.Repo.RecordOperation(unlockCtx, caller, operationlog.ActionLockoutRelease, s.now(), target))
}
