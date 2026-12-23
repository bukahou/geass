package model

import (
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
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
//
// 权限值与「有没有这项权限」的判断在 pkg/permission。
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
