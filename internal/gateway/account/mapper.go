// mapper.go: account BFF 防腐层 (user 服务 proto → 对外 auth DTO)。
package account

import (
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"google.golang.org/protobuf/types/known/timestamppb"

	api "github.com/bukahou/geass/gen/openapi"
	userv1 "github.com/bukahou/geass/gen/user/v1"
)

func ptr[T any](v T) *T { return &v }

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func positiveOrNil(n int64) *int64 {
	if n <= 0 {
		return nil
	}
	return &n
}

func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

func toAuthUserDTO(u *userv1.User) api.AuthUser {
	if u == nil {
		return api.AuthUser{}
	}
	return api.AuthUser{
		// ⚠️ 下游传来的是 UUID 字符串; 解析失败时给零值而不是报错 ——
		// 这是一条【展示用】的映射, 不做认证决策, 让整个响应因为一个
		// 畸形 id 而失败得不偿失。真正的门禁在 middleware。
		Id:       parseUUID(u.Id),
		Username: u.Username,
		// ⭐ 空数组是正常状态(普通注册用户), ⛔ 前端不得解释成"未加载"。
		Permissions:   emptyIfNil(u.Permissions),
		Name:          ptr(u.Name),
		Email:         ptr(u.Email),
		AvatarUrl:     ptr(u.AvatarUrl),
		Status:        ptr(u.Status),
		EmailVerified: ptr(u.EmailVerified),
		CreatedAt:     timePtr(u.CreatedAt),
		AuthType:      authTypeOf(u.AuthType),
	}
}

// authTypeOf 不认识的不给: 页面分不清是哪种账号时, 宁可先不显示「账号与安全」。
func authTypeOf(v string) *api.AuthType {
	if t := api.AuthType(v); t.Valid() {
		return &t
	}
	return nil
}

func toAuthResultDTO(r *userv1.LoginResponse) api.AuthResult {
	if r == nil {
		return api.AuthResult{}
	}
	return api.AuthResult{
		AccessToken:      r.AccessToken,
		RefreshToken:     r.RefreshToken,
		AccessExpiresAt:  timePtr(r.AccessExpiresAt),
		RefreshExpiresAt: timePtr(r.RefreshExpiresAt),
		User:             toAuthUserDTO(r.User),
	}
}

// toSessionDTO 设好密码之后直接登录好的这台设备; 没登录上给 nil。
func toSessionDTO(r *userv1.LoginResponse) *api.AuthResult {
	if r == nil {
		return nil
	}
	return ptr(toAuthResultDTO(r))
}

func toPasswordSetDTO(set *userv1.PasswordSet) api.PasswordSetResult {
	session := toSessionDTO(set.GetSession())
	return api.PasswordSetResult{
		Session: session, SignInAgain: session == nil,
		PasswordBreached: set.GetPasswordBreached(), BreachCount: positiveOrNil(set.GetBreachCount()), BreachChecked: set.GetBreachChecked(),
	}
}

func toAccountRulesDTO(r *userv1.GetAccountRulesResponse) api.AccountRules {
	return api.AccountRules{
		RegistrationOpen: r.GetRegistrationOpen(),
		Username:         api.UsernameRules{MinLength: r.GetUsernameMinLength(), MaxLength: r.GetUsernameMaxLength(), Pattern: r.GetUsernamePattern()},
		Password:         api.PasswordRules{MinLength: r.GetPasswordMinLength(), MaxLength: r.GetPasswordMaxLength()},
		Code:             api.CodeRules{Length: r.GetCodeLength(), TtlSeconds: r.GetCodeTtlSeconds()},
	}
}

func toRefreshResultDTO(r *userv1.RefreshResponse) api.RefreshResult {
	if r == nil {
		return api.RefreshResult{}
	}
	return api.RefreshResult{
		AccessToken:     r.AccessToken,
		AccessExpiresAt: timePtr(r.AccessExpiresAt),
		// ⭐ 透传新 refresh —— 前端(2026-09-05 已先行上线)会存下它。
		RefreshToken:     r.RefreshToken,
		RefreshExpiresAt: timePtr(r.RefreshExpiresAt),
	}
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

// toSessionItemDTO 把会话映射成对外视图。
//
// ⛔ 不带任何凭证 —— refresh 明文不存在(只存哈希), 哈希也不返回:
// 它是存储层的内部事, 带出来只增加泄漏面而没有用途。
func toSessionItemDTO(s *userv1.Session) api.SessionItem {
	if s == nil {
		return api.SessionItem{}
	}
	return api.SessionItem{
		Id:           s.Id,
		DeviceInfo:   ptr(s.DeviceInfo),
		IpAddress:    ptr(s.IpAddress),
		CreatedAt:    timePtr(s.CreatedAt),
		LastActiveAt: timePtr(s.LastActiveAt),
		ExpiresAt:    timePtr(s.ExpiresAt),
		// ⭐ 服务端判定的当前会话标记, 前端直接用。
		IsCurrent: s.IsCurrent,
	}
}
