// mapper.go: admin BFF 防腐层 (user 服务 proto User → 对外 AdminUser DTO)。
// proto User 本身不含 password, DTO 直接全量映射。
package admin

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	api "github.com/bukahou/geass-v3/gen/openapi"
	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
)

func ptr[T any](v T) *T { return &v }

func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

func totalPages(total int64, pageSize int32) int32 {
	if pageSize <= 0 {
		return 0
	}
	return int32((total + int64(pageSize) - 1) / int64(pageSize))
}

func toAdminUserDTO(u *userv1.User) api.AdminUser {
	if u == nil {
		return api.AdminUser{}
	}
	return api.AdminUser{
		Id:          u.Id,
		Username:    u.Username,
		Role:        u.Role,
		Status:      u.Status,
		Name:        ptr(u.Name),
		Email:       ptr(u.Email),
		AvatarUrl:   ptr(u.AvatarUrl),
		Avatar:      ptr(u.Avatar),
		LastLoginAt: timePtr(u.LastLoginAt),
		LoginCount:  ptr(u.LoginCount),
		// 区分本地密码账号与第三方账号 —— 管理端据此决定要不要显示密码相关操作
		AuthType:      adminAuthType(u.AuthType),
		UpstreamEmail: ptr(u.UpstreamEmail),
		EmailVerified: ptr(u.EmailVerified),
		CreatedAt:     timePtr(u.CreatedAt),
		UpdatedAt:     timePtr(u.UpdatedAt),
	}
}

func toAdminUserDTOs(us []*userv1.User) []api.AdminUser {
	out := make([]api.AdminUser, 0, len(us))
	for _, u := range us {
		out = append(out, toAdminUserDTO(u))
	}
	return out
}

func toAdminUserPageDTO(p *userv1.UserPage) api.AdminUserPage {
	if p == nil {
		return api.AdminUserPage{List: []api.AdminUser{}}
	}
	return api.AdminUserPage{
		List:       toAdminUserDTOs(p.Items),
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}

// adminAuthType 把 proto 的裸字符串转成 DTO 的枚举类型。
//
// 空值当作 password: 存量用户是在 auth_type 列存在之前建的, DB 的 DEFAULT
// 已经把它们填成 password, 但历史数据或直接写库的行可能是空 ——
// 那时"本地密码账号"是唯一安全的假设 (它不会让管理端误以为某个账号没有密码)。
func adminAuthType(v string) *api.AdminUserAuthType {
	t := api.AdminUserAuthType(v)
	if v == "" {
		t = api.Password
	}
	return &t
}
