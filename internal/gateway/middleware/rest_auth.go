package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// RESTAuthMiddleware 是 /api/* (对外 REST BFF) 的验签 + 角色中间件。
//
// 跟旧的 AuthMiddleware (Connect path) 平行, 但按 REST 路径前缀分类:
//   - 公开前缀 (publicPrefixes): 直接放行 (media 浏览 / auth 登录注册)
//   - 成人内容前缀 (adultPrefixes): 登录 + 具备 content:adult
//   - admin 前缀 (adminPrefixes): 登录 + 具备 user:manage
//   - 其余: 默认需登录 (安全默认; profile / history / favorite 等)
//
// 2026-08-24: /api-old 废弃端点已整体删除, 原先那段 /api-old → /api 路径归一化
// (少了它成人门禁会被绕过) 随之移除。
//
// # ⚠️ 权限【不在 token 里】, 门禁时现查 (§22.4 决定④)
//
// 那免掉了"权限变更必须吊销会话"整条要求 —— 改权限即时生效。
// 代价是门禁路径上多一次 user.GetPermissions 调用 (下游有 Redis 缓存, 内网 ~1ms)。
//
// ⚠️ 只有【命中受限前缀】时才去查权限 —— history / favorite 这类
// 只要求"有 user_id"的热路径不付这个成本。
//
// 验签通过后把 X-User-Id / X-User-Permissions / X-User-Name 注入 r.Header,
// BFF 的 forwardMetadata strict 中间件再把它们透传给下游 Connect 请求 (收为 metadata)。
type RESTAuthMiddleware struct {
	authClient     client.AuthClient
	permClient     client.PermissionClient
	publicPrefixes []string
	adultPrefixes  []string
	adminPrefixes  []string
	logger         *slog.Logger
}

// NewRESTAuth 构造 REST 验签中间件。
func NewRESTAuth(
	authClient client.AuthClient,
	permClient client.PermissionClient,
	publicPrefixes, adultPrefixes, adminPrefixes []string,
	logger *slog.Logger,
) *RESTAuthMiddleware {
	if logger == nil {
		logger = slog.Default()
	}
	return &RESTAuthMiddleware{
		authClient:     authClient,
		permClient:     permClient,
		publicPrefixes: publicPrefixes,
		adultPrefixes:  adultPrefixes,
		adminPrefixes:  adminPrefixes,
		logger:         logger,
	}
}

// Handler 包装 next (net/http middleware)。
func (m *RESTAuthMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// 1. 公开前缀 → 直接放行
		if hasAnyPrefix(path, m.publicPrefixes) {
			next.ServeHTTP(w, r)
			return
		}

		// 2. 其余一律需登录: 提取 + 验 accessToken
		auth := r.Header.Get(AuthHeaderName)
		if !strings.HasPrefix(auth, BearerPrefix) {
			m.deny(w, http.StatusUnauthorized, "unauthenticated", "缺少 Authorization: Bearer <token>", false)
			return
		}
		token := strings.TrimPrefix(auth, BearerPrefix)
		if token == "" {
			m.deny(w, http.StatusUnauthorized, "unauthenticated", "Bearer token 为空", false)
			return
		}

		result, err := m.authClient.Verify(r.Context(), token)
		if err != nil {
			if errors.Is(err, client.ErrTokenExpired) {
				m.deny(w, http.StatusUnauthorized, "unauthenticated", "token 已过期", true)
				return
			}
			if errors.Is(err, client.ErrTokenInvalid) {
				m.deny(w, http.StatusUnauthorized, "unauthenticated", "token 无效", false)
				return
			}
			m.logger.WarnContext(r.Context(), "REST 验签调用失败", "err", err)
			m.deny(w, http.StatusUnauthorized, "unauthenticated", "验签失败", false)
			return
		}

		// 3. 注入下游 header (forwardMetadata 接力透传)
		userID := extractUserID(result.Claims)
		if userID == "" {
			// ⛔ 验签通过却没有 userId claim —— 不该发生, 保守拒绝。
			m.logger.WarnContext(r.Context(), "token 验签通过但缺少 userId claim")
			m.deny(w, http.StatusUnauthorized, "unauthenticated", "token 缺少用户标识", false)
			return
		}
		r.Header.Set(MetadataKeyUserID, userID)
		if username, ok := result.Claims["username"].(string); ok {
			r.Header.Set(MetadataKeyUsername, username)
		}

		// 4. 受限前缀 → 现查权限。
		//
		// ⚠️ 只在命中受限前缀时查 —— history / favorite 这类只要求"有 user_id"
		// 的热路径不付这次调用的成本。
		// ⚠️ 因此 X-User-Permissions 只在受限路径上被注入。下游若在别处依赖它,
		// 看到的是缺失 —— 而 admin 服务对缺失的处置是【拒绝】(fail-closed), 这是对的。
		needAdult := hasAnyPrefix(path, m.adultPrefixes)
		needAdmin := hasAnyPrefix(path, m.adminPrefixes)
		if needAdult || needAdmin {
			perms, err := m.permClient.GetPermissions(r.Context(), userID)
			if err != nil {
				// ⛔ 查不到权限时【拒绝】而不是放行。
				// 一次下游故障变成一次越权, 代价远大于一次 503。
				m.logger.WarnContext(r.Context(), "查询用户权限失败, 已按拒绝处理",
					"err", err, "path", path)
				m.deny(w, http.StatusForbidden, "permission_denied", "无法确认权限", false)
				return
			}
			r.Header.Set(MetadataKeyPermissions, strings.Join(perms, ","))

			set := permSet(perms)
			if needAdult && !set(permContentAdult) {
				m.deny(w, http.StatusForbidden, "permission_denied", "权限不足", false)
				return
			}
			if needAdmin && !set(permUserManage) {
				m.deny(w, http.StatusForbidden, "permission_denied", "需要管理员权限", false)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// deny 写统一错误响应 {code,message}。expired 时带 X-Token-Expired 头 (前端识别)。
func (m *RESTAuthMiddleware) deny(w http.ResponseWriter, status int, code, msg string, expired bool) {
	if expired {
		w.Header().Set("X-Token-Expired", "true")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"code":"` + code + `","message":"` + msg + `"}`))
}

// hasAnyPrefix 判断 path 是否命中任一前缀。
func hasAnyPrefix(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// 本网关认识的权限值。
//
// ⛔ 不 import user 包 —— gateway 与 L1 服务互不 import 是本仓铁律。
// ⚠️ 值必须与 user/model 的常量一致。对不上的后果分两种:
// 拼成一个不存在的权限 = 永远拒绝(会被立刻发现); 拼成另一个恰好存在的
// 权限 = 越权(不会被发现)。所以⛔不要"顺手"改这两个字符串。
const (
	permContentAdult = "content:adult"
	permUserManage   = "user:manage"
	permAll          = "*"
)

// permSet 返回一个判定函数。
//
// ⛔ 只支持精确匹配与单个 `*` —— 与 user/model.Set.Has 同一规则。
// 部分通配匹配器是安全 bug 的产地: 它要正确处理分隔符边界、空段、转义,
// 而每一个疏漏都是一次越权。
func permSet(perms []string) func(string) bool {
	m := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		m[p] = struct{}{}
	}
	return func(want string) bool {
		if _, ok := m[permAll]; ok {
			return true
		}
		_, ok := m[want]
		return ok
	}
}
