package middleware

import (
	"strconv"

	"github.com/bukahou/geass/pkg/identity"
)

// 网关注入给下游的"可信身份"请求头, 以及从 JWT claims 取身份的辅助函数。
//
// ⭐ 2026-09-30 从旧的 Connect 验签中间件 (auth.go) 挪出来: 那个中间件随「旧 Connect 透传」
//   一起删除, 而这些常量与函数是 REST 验签 (rest_auth.go) 也在用的, 所以单独成文件留下。
//
// ⚠️ 这几个头只能由网关验签后注入, 客户端不得携带 —— rest_auth.go 在放行前会无条件剥离它们。

// AuthHeaderName 客户端传 JWT 的 HTTP header。
const AuthHeaderName = "Authorization"

// BearerPrefix Authorization header 前缀。
const BearerPrefix = "Bearer "

// MetadataKeyUserID gateway 注入下游的 user_id metadata。
const MetadataKeyUserID = identity.HeaderUserID

// MetadataKeyPermissions 同上, 注入权限集 (逗号分隔)。
//
// ⚠️ 只在 gateway 【实际查过权限】的请求上出现 —— 即命中受限前缀的那些。
// 下游对"缺失"的正确处置是拒绝 (fail-closed), ⛔ 不是跳过检查。
const MetadataKeyPermissions = "X-User-Permissions"

// MetadataKeyUsername 同上, 注入 username。
const MetadataKeyUsername = "X-User-Name"

// MetadataKeySessionID 是 access token 的 sid claim —— 当前请求所属的会话。
//
// ⭐ 它让「当前会话是哪条」可以从 token 本身判定, ⛔ 而不必让客户端把
// refresh 明文传上来 —— 后者是把长期凭证塞进一个只需要读的请求。
const MetadataKeySessionID = identity.HeaderSessionID

// extractUserID 从 claims 取 userId (JWT 数字 claim 反序列化为 float64)。
func extractUserID(claims map[string]any) string {
	v, ok := claims["userId"]
	if !ok {
		return ""
	}
	switch n := v.(type) {
	case float64:
		return strconv.FormatInt(int64(n), 10)
	case int64:
		return strconv.FormatInt(n, 10)
	case int:
		return strconv.Itoa(n)
	case string:
		return n
	}
	return ""
}
