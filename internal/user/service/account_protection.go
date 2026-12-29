package service

import (
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/permission"
)

// 哪个账号的哪一项不能改 —— 只在这里判断: 写之前拦, 显示时也按它说明原因。
//
// 这几条合起来保证改完以后总还有人能进后台: 动手的人自己必须是能登录的管理员 (在事务里锁住之后再确认),
// 而谁都改不了自己, 所以每一次改完, 至少动手的那个人还在。

// ProtectionReason 为什么不能改。
type ProtectionReason int

const (
	ProtectedSelf     ProtectionReason = iota + 1 // 自己
	ProtectedWildcard                             // 有全部权限的账号
	ProtectedManager                              // 管理员, 要先撤掉管理员才能停用
)

// protectedAction 要对这个账号做什么。只影响怎么说, ⛔ 不影响判据。
type protectedAction int

const (
	changingAccess  protectedAction = iota // 改权限、改状态
	issuingPassword                        // 发设定码 (重置密码)
)

// ProtectedError 这个账号的这一项不能改。文案直接给用户看。
type ProtectedError struct {
	Reason ProtectionReason
	action protectedAction
}

func (e *ProtectedError) Error() string {
	manager := "「" + permission.Label(permission.UserManage) + "」"
	if e.action == issuingPassword {
		switch e.Reason {
		case ProtectedSelf:
			return "自己的密码，在「账号与安全」里改"
		case ProtectedWildcard:
			return "有全部权限的账号，不能在这里重置密码"
		default:
			return "要重置这个账号的密码，先关掉它的" + manager
		}
	}
	switch e.Reason {
	case ProtectedSelf:
		return "自己的权限和状态，要由另一位管理员来改"
	case ProtectedWildcard:
		return "有全部权限的账号，不能在这里改"
	default:
		return "要封禁这个账号，先关掉它的" + manager
	}
}

// protectPermissions 能不能改 (给或收) 这个账号的权限; nil = 能。
func protectPermissions(self bool, perms permission.Set) *ProtectedError {
	return protectBasics(self, perms, changingAccess)
}

func protectBasics(self bool, perms permission.Set, action protectedAction) *ProtectedError {
	switch {
	case self:
		return &ProtectedError{Reason: ProtectedSelf, action: action}
	case perms.Has(permission.All):
		return &ProtectedError{Reason: ProtectedWildcard, action: action}
	}
	return nil
}

// protectControl 能不能让这个人进不来, 或换一个人进来 (封禁, 重置密码); nil = 能。
//
// ⭐ 两件事同一套判据: 拿着设定码的人就能登录那个账号, 所以能重置一个管理员, 就等于能变成他。
func protectControl(self bool, perms permission.Set, action protectedAction) *ProtectedError {
	if err := protectBasics(self, perms, action); err != nil {
		return err
	}
	if perms.Has(permission.UserManage) {
		return &ProtectedError{Reason: ProtectedManager, action: action}
	}
	return nil
}

// protectStatus 能不能把这个账号改成 to 状态; nil = 能。解封管理员不拦: 那不会让他少进后台。
func protectStatus(self bool, perms permission.Set, to model.Status) *ProtectedError {
	if to.CanLogin() {
		return protectPermissions(self, perms)
	}
	return protectControl(self, perms, changingAccess)
}

// protectSetupCode 能不能给这个账号发设定码 (重置密码); nil = 能。
func protectSetupCode(self bool, perms permission.Set) *ProtectedError {
	return protectControl(self, perms, issuingPassword)
}

// setupCodeNote 不能给这个账号发设定码时, 为什么; 空 = 能发。
func setupCodeNote(a Account) string {
	if blocked := protectSetupCode(a.Self, permission.NewSet(a.Permissions)); blocked != nil {
		return blocked.Error()
	}
	switch {
	case a.Kind != model.KindLocal:
		return "用 " + a.ProviderName + " 登录的账号，没有密码"
	case !a.Status.CanLogin():
		return "这个账号现在不能登录，先恢复它的状态"
	}
	return ""
}
