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
		Id:            u.Id,
		Username:      u.Username,
		Role:          u.Role,
		Status:        u.Status,
		Name:          ptr(u.Name),
		Email:         ptr(u.Email),
		AvatarUrl:     ptr(u.AvatarUrl),
		Avatar:        ptr(u.Avatar),
		LastLoginAt:   timePtr(u.LastLoginAt),
		LoginCount:    ptr(u.LoginCount),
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
