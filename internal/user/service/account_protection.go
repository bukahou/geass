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

// ProtectedError 这个账号的这一项不能改。文案直接给用户看。
type ProtectedError struct{ Reason ProtectionReason }

func (e *ProtectedError) Error() string {
	switch e.Reason {
	case ProtectedSelf:
		return "自己的权限和状态，要由另一位管理员来改"
	case ProtectedWildcard:
		return "有全部权限的账号，不能在这里改"
	default:
		return "要封禁这个账号，先关掉它的「" + permission.Label(permission.UserManage) + "」"
	}
}

// protectPermissions 能不能改 (给或收) 这个账号的权限; nil = 能。
func protectPermissions(self bool, perms model.Set) *ProtectedError {
	switch _, wildcard := perms[permission.All]; {
	case self:
		return &ProtectedError{ProtectedSelf}
	case wildcard:
		return &ProtectedError{ProtectedWildcard}
	}
	return nil
}

// protectStatus 能不能把这个账号改成 to 状态; nil = 能。解封管理员不拦: 那不会让他少进后台。
func protectStatus(self bool, perms model.Set, to model.Status) *ProtectedError {
	if err := protectPermissions(self, perms); err != nil {
		return err
	}
	if !to.CanLogin() && perms.Has(permission.UserManage) {
		return &ProtectedError{ProtectedManager}
	}
	return nil
}
