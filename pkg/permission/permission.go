// Package permission 是权限值与它们叫法的词表。
//
// 授权、门禁、后台显示都用这一份。谁有什么权限、能不能改, 由 user 服务判断, 不在这里。
package permission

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

var labels = map[string]string{
	ContentAdult:  "私密内容",
	ContentManage: "内容管理",
	UserManage:    "管理员",
	All:           "全部权限",
}

// Label 权限的叫法; 不认识的值原样返回。
func Label(value string) string {
	if label, ok := labels[value]; ok {
		return label
	}
	return value
}
