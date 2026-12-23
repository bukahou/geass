// Package permission 是权限值、叫法与「有没有这项权限」的唯一出处。
//
// 授权、门禁、后台显示都用这一份; 前端的值由契约枚举 PermissionKey 生成, 与这里逐个核对。
// 谁有什么权限、能不能改, 由 user 服务判断, 不在这里。
//
// 加一项权限: 在 vocabulary 里加一行, 其余要改的地方由测试指出。
package permission

import "slices"

const (
	// ContentAdult 能看私密空间的作品。
	ContentAdult = "content:adult"
	// ContentManage 作品管理 (预留, 没有门禁用它)。
	ContentManage = "content:manage"
	// UserManage 管理员: 能进后台, 能改别人的权限与账号状态。
	UserManage = "user:manage"
	// All 全部权限。
	All = "*"
)

// vocabulary 全部权限值与叫法, 顺序固定。
var vocabulary = []struct{ value, label string }{
	{ContentAdult, "私密内容"},
	{ContentManage, "内容管理"},
	{UserManage, "管理员"},
	{All, "全部权限"},
}

// Values 全部权限值, 顺序固定。
func Values() []string {
	out := make([]string, len(vocabulary))
	for i, p := range vocabulary {
		out[i] = p.value
	}
	return out
}

// Known 是不是登记过的权限值。
func Known(value string) bool { return slices.Contains(Values(), value) }

// Label 权限的叫法; 不认识的值原样返回。
func Label(value string) string {
	for _, p := range vocabulary {
		if p.value == value {
			return p.label
		}
	}
	return value
}
