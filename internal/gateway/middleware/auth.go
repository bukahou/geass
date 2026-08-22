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

// MetadataKeyRole 同上, 注入 role。
const MetadataKeyRole = "X-User-Role"

// MetadataKeyUsername 同上, 注入 username。
const MetadataKeyUsername = "X-User-Name"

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
		if role := extractRole(result.Claims); role != "" {
			r.Header.Set(MetadataKeyRole, role)
		}
		if username, ok := result.Claims["username"].(string); ok {
			r.Header.Set(MetadataKeyUsername, username)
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

// extractRole 同上, 取 role。
func extractRole(claims map[string]any) string {
	v, ok := claims["role"]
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
