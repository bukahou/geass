package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// RESTAuthMiddleware 是 /api/* (对外 REST BFF) 的验签 + 角色中间件。
//
// 跟旧的 AuthMiddleware (Connect path) 平行, 但按 REST 路径前缀分类:
//   - 公开前缀 (publicPrefixes): 直接放行 (media 浏览 / auth 登录注册)
//   - 需角色前缀 (rolePrefixes): 登录 + role >= minRole (成人内容)
//   - admin 前缀 (adminPrefixes): 登录 + role >= adminMinRole (人员管理后台)
//   - 其余: 默认需登录 (安全默认; profile / history / favorite 等)
//
// 验签通过后把 X-User-Id / X-User-Role / X-User-Name 注入 r.Header,
// BFF 的 forwardMetadata strict 中间件再把它们透传给下游 Connect 请求 (收为 metadata)。
type RESTAuthMiddleware struct {
	authClient     client.AuthClient
	publicPrefixes []string
	rolePrefixes   []string
	minRole        int
	adminPrefixes  []string
	adminMinRole   int
	logger         *slog.Logger
}

// NewRESTAuth 构造 REST 验签中间件。
func NewRESTAuth(authClient client.AuthClient, publicPrefixes, rolePrefixes []string, minRole int, adminPrefixes []string, adminMinRole int, logger *slog.Logger) *RESTAuthMiddleware {
	if logger == nil {
		logger = slog.Default()
	}
	return &RESTAuthMiddleware{
		authClient:     authClient,
		publicPrefixes: publicPrefixes,
		rolePrefixes:   rolePrefixes,
		minRole:        minRole,
		adminPrefixes:  adminPrefixes,
		adminMinRole:   adminMinRole,
		logger:         logger,
	}
}

// Handler 包装 next (net/http middleware)。
func (m *RESTAuthMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// /api-old/* 是废弃端点的观察期路径 (契约里 /api → /api-old 迁移),
		// 前缀匹配前归一化回 /api/, 让 public/role/admin 三类门禁与迁移前完全一致
		// (否则 /api-old/av 不命中 role 前缀 = 成人门禁被绕过)。
		//
		// ⚠️ 删除时机: web 端已于 2026-08-24 清零对 /api-old 的引用, 但 **iOS 端仍有 9 处**
		// 活跃调用 (listAnime / listTags / listAvActresses / 各资源 used-tags 等),
		// 所以 /api-old 与本段归一化都**还不能删**。iOS 迁移完成后一并移除。
		// rest_auth_test.go 的 TestRESTAuth_ApiOldNormalization 锁住了这段逻辑。
		path := r.URL.Path
		if strings.HasPrefix(path, "/api-old/") {
			path = "/api/" + strings.TrimPrefix(path, "/api-old/")
		}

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
		roleStr := extractRole(result.Claims)
		if userID := extractUserID(result.Claims); userID != "" {
			r.Header.Set(MetadataKeyUserID, userID)
		}
		if roleStr != "" {
			r.Header.Set(MetadataKeyRole, roleStr)
		}
		if username, ok := result.Claims["username"].(string); ok {
			r.Header.Set(MetadataKeyUsername, username)
		}

		// 4. 需角色前缀 → 额外校验 role >= minRole
		if hasAnyPrefix(path, m.rolePrefixes) {
			role, _ := strconv.Atoi(roleStr)
			if role < m.minRole {
				m.deny(w, http.StatusForbidden, "permission_denied", "权限不足", false)
				return
			}
		}

		// 5. admin 前缀 → 额外校验 role >= adminMinRole (人员管理后台)
		if hasAnyPrefix(path, m.adminPrefixes) {
			role, _ := strconv.Atoi(roleStr)
			if role < m.adminMinRole {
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
