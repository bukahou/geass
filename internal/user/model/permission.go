package model

import (
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/permission"
)

// Permission 对应 geass.user_permissions（见 cross-exam §22.4）。
//
// # 为什么权限不在 users 表里
//
// 用户 2026-09-04 的原则：「用户模型是用户模型，功能模型是功能模型，
// 两个互不相干，功能模型最多使用用户 id 进行关联。这才是 RDB 的初衷。」
// 权限同理 —— 它不是用户的属性，是一条 (用户, 权限) 的关系。
//
// # ⭐「刚注册用户没有任何权限」不是缺陷，是事实
//
// 注册买到的是【身份】（一个存收藏/历史的位置），不是【权力】。
// 旧模型的缺陷在于 role=1 假装它是一个权限档位，
// 把「有账号」和「有权限」混成了同一个数字。
//
// ⚠️ 所以实现时⛔不得「顺手给新用户一个默认权限」—— 空集是正确答案。
// 收藏与历史只要求「有 user_id」，它们不是权限。
type Permission struct {
	UserID     binuuid.ID `gorm:"column:user_id;primaryKey"`
	Permission string     `gorm:"column:permission;primaryKey"`
	GrantedAt  time.Time  `gorm:"column:granted_at"`
	// ExpiresAt 留列（VIP 天然有期限），过期逻辑可后做。
	ExpiresAt *time.Time `gorm:"column:expires_at"`
	// GrantedBy 仅 atlhyper 需要（破坏性集群操作的审计要素），geass 侧留空。
	GrantedBy *binuuid.ID `gorm:"column:granted_by"`
}

func (Permission) TableName() string { return "user_permissions" }

// geass-v3 的权限值。
//
// ⭐ 格式三家统一（`<资源>:<动作>` 或 `*`），但【值不共享】——
// 与「共享模块永远不解释 role 值」同源：一个模块一旦开始理解某个值的含义，
// 它就绑死了那一家的业务。
const (
	// PermContentAdult 成人内容（av / 里番）—— 替代旧的 role >= 2。
	PermContentAdult = permission.ContentAdult
	// PermContentManage 媒体资源管理（预留，当前无门禁点使用）。
	PermContentManage = permission.ContentManage
	// PermUserManage 人员管理 —— 替代旧的 role >= 3。
	PermUserManage = permission.UserManage
	// PermAll 超级管理员。
	PermAll = permission.All
)

// Set 是一个用户的权限集合。
//
// ⚠️ 它是【值类型的判定器】，不做任何 I/O —— 这让权限判定可以被穷举单测，
// 也让「从哪里读权限」（DB / 缓存 / 注入）与「怎么判定」彻底分开。
type Set map[string]struct{}

// NewSet 从权限字符串列表构造。
func NewSet(perms []string) Set {
	s := make(Set, len(perms))
	for _, p := range perms {
		s[p] = struct{}{}
	}
	return s
}

// Has 报告是否具备某权限。
//
// ⛔ 只支持【精确匹配】与【单个 `*`】，不做 `content:*` 这类部分通配。
//
// 理由（§22.4）：匹配器是安全 bug 的产地。一个前缀通配实现要正确处理
// 分隔符边界、空段、转义 —— 而每一个疏漏都是一次越权。
// 精确匹配没有边界可言，它的正确性不依赖任何解析。
//
// ⚠️ 需要「某资源的全部动作」时，正确做法是【授予多条精确权限】，
// 而不是让匹配器去猜。授予是一次可审计的写操作，猜不是。
func (s Set) Has(perm string) bool {
	if _, ok := s[PermAll]; ok {
		return true
	}
	_, ok := s[perm]
	return ok
}

// HasAny 报告是否具备其中任意一条。
func (s Set) HasAny(perms ...string) bool {
	for _, p := range perms {
		if s.Has(p) {
			return true
		}
	}
	return false
}

// IsEmpty 报告权限集是否为空。
//
// ⚠️ 空集是【正常状态】（普通注册用户），⛔ 不是错误、不是「还没加载」。
// 调用方若需要区分「没有权限」与「读取失败」，那必须由错误返回值表达，
// 不能靠集合是否为空来推断 —— 那会让一次读取故障变成一次静默的降权，
// 或者更糟：变成一次静默的放行。
func (s Set) IsEmpty() bool { return len(s) == 0 }
