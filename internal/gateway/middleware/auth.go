package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// AuthHeaderName 客户端传 JWT 的 HTTP header。
const AuthHeaderName = "Authorization"

// BearerPrefix Authorization header 前缀。
const BearerPrefix = "Bearer "

// MetadataKeyUserID gateway 注入下游的 user_id metadata。
const MetadataKeyUserID = "X-User-Id"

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
const MetadataKeySessionID = "X-Session-Id"

// Auth 是验签中间件。
//
// 流程:
//  1. 公开 path → 直接放行 (PathClassifier 判断)
//  2. 私有 path:
//     a. 提取 Authorization: Bearer <token>
//     b. 调 auth.Verify(token)
//     c. 提取 claims (userId / role / username), 注入到 request header (转发下游)
//     d. 放行
//  3. 任一步失败 → 401 + X-Token-Expired: true (过期)
//
// 注: 把 user_id 注入到 HTTP header 而非 gRPC metadata。
// Connect-RPC 把 HTTP header 透传为 metadata, 下游用 req.Header().Get("x-user-id") 取出 (case-insensitive)。
type AuthMiddleware struct {
	authClient client.AuthClient
	classifier *PathClassifier
	logger     *slog.Logger
}

// NewAuth 构造 Auth middleware。
func NewAuth(authClient client.AuthClient, classifier *PathClassifier, logger *slog.Logger) *AuthMiddleware {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthMiddleware{
		authClient: authClient,
		classifier: classifier,
		logger:     logger,
	}
}

// Handler 包装 next handler 返回带验签的新 handler (net/http middleware 模式)。
func (m *AuthMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// ⛔ 与 REST 中间件同一条理由: 网关注入的身份头, 客户端不得携带。
		// 见 rest_auth.go 顶部那段注释 —— 这条链同样会把 header 透传给下游。
		r.Header.Del(MetadataKeyUserID)
		r.Header.Del(MetadataKeyPermissions)
		r.Header.Del(MetadataKeyUsername)
		r.Header.Del(MetadataKeySessionID)
		r.Header.Del("X-User-Role")

		// 0. 未知 path → 跳过验签让 router 返 404 (区分 "no route" vs "unauthorized")
		if !m.classifier.IsKnown(r.URL.Path) {
			m.logger.DebugContext(r.Context(), "未知 path, 跳过验签", "path", r.URL.Path)
			next.ServeHTTP(w, r)
			return
		}

		// 1. 公开 path 直接放行
		if m.classifier.IsPublic(r.URL.Path) {
			m.logger.DebugContext(r.Context(), "公开 path, 跳过验签", "path", r.URL.Path)
			next.ServeHTTP(w, r)
			return
		}

		// 2. 提取 token
		auth := r.Header.Get(AuthHeaderName)
		if !strings.HasPrefix(auth, BearerPrefix) {
			m.respond401(w, "缺少 Authorization: Bearer <token>", false)
			return
		}
		token := strings.TrimPrefix(auth, BearerPrefix)
		if token == "" {
			m.respond401(w, "Bearer token 为空", false)
			return
		}

		// 3. 调 auth.Verify
		result, err := m.authClient.Verify(r.Context(), token)
		if err != nil {
			if errors.Is(err, client.ErrTokenExpired) {
				m.respond401(w, "token 已过期", true)
				return
			}
			if errors.Is(err, client.ErrTokenInvalid) {
				m.respond401(w, "token 无效", false)
				return
			}
			m.logger.WarnContext(r.Context(), "auth.Verify 调用失败", "err", err)
			m.respond401(w, "验签失败: "+err.Error(), false)
			return
		}

		// 4. 注入下游 header (Connect 透传为 metadata)
		if userID := extractUserID(result.Claims); userID != "" {
			r.Header.Set(MetadataKeyUserID, userID)
		}
		// ⛔ 【不注入权限】—— 权限不在 token 里 (§22.4 决定④)。
		// 这条 Connect 路径没有受限前缀的概念, 因此也不查权限;
		// 需要权限的下游走 REST BFF 那条路。
		if username, ok := result.Claims["username"].(string); ok {
			r.Header.Set(MetadataKeyUsername, username)
		}
		if sid, ok := result.Claims["sid"].(string); ok && sid != "" {
			r.Header.Set(MetadataKeySessionID, sid)
		}

		m.logger.DebugContext(r.Context(), "验签通过", "path", r.URL.Path, "user_id", r.Header.Get(MetadataKeyUserID))

		// 5. 放行
		next.ServeHTTP(w, r)
	})
}

// respond401 统一返 401 响应 (含 X-Token-Expired header 给前端识别)。
func (m *AuthMiddleware) respond401(w http.ResponseWriter, msg string, expired bool) {
	if expired {
		w.Header().Set("X-Token-Expired", "true")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"code":"unauthenticated","message":"` + msg + `"}`))
}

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
