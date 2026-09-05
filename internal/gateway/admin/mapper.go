// mapper.go: admin BFF 防腐层 (user 服务 proto User → 对外 AdminUser DTO)。
// proto User 本身不含 password, DTO 直接全量映射。
package admin

import (
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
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
		Id:          parseUUID(u.Id),
		Username:    u.Username,
		Permissions: emptyIfNil(u.Permissions),
		Status:      u.Status,
		Name:        ptr(u.Name),
		Email:       ptr(u.Email),
		AvatarUrl:   ptr(u.AvatarUrl),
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

// parseUUID 把下游传来的 UUID 字符串转成契约类型。
//
// ⚠️ 解析失败返回零值而不是报错: 这是一条【展示用】的映射, 不做任何认证决策。
// 让整个响应因为一个畸形 id 失败, 代价大于收益 —— 真正的门禁在 middleware,
// 那里解析失败是要拒绝的。⛔ 不要把这里的宽容照搬过去。
func parseUUID(s string) openapi_types.UUID {
	u, err := uuid.Parse(s)
	if err != nil {
		return openapi_types.UUID{}
	}
	return u
}

// emptyIfNil 把 nil 权限切片归一成空数组。
//
// ⚠️ protojson 会【整个省略】空的 repeated 字段, 于是 Go 侧拿到 nil,
// 序列化成 JSON 就是 null —— 而契约里 permissions 是 required。
//
// ⭐ 更要紧的是语义: null 与 [] 在这里不是同一件事。
// [] = 「这个用户没有任何权限」(普通注册用户的正常状态),
// null 会诱使消费方写 `if (!permissions)` 这种把「没有权限」和
// 「没拿到数据」合并的判断 —— 而那两者的正确处置相反。
func emptyIfNil(perms []string) []string {
	if perms == nil {
		return []string{}
	}
	return perms
}
