// Package middleware 实现 gateway 的中间件链。
package middleware

import "strings"

// KnownServicePrefixes 是 gateway 已知的下游 service 前缀。
// 命中 = 已知路径; 未命中 = 让 router 返 404 (不应触发验签 401 误导用户)。
//
// 跟 router.go 的 resolveBackend 路由表对齐, 加新下游时两处同步改。
var KnownServicePrefixes = []string{
	"auth.v1.",
	"user.v1.",
	"media.",
	"history.v1.",
	"favorite.v1.",
}

// PathClassifier 判断 Connect path 的归类: 公开 / 私有 / 未知。
//
// 输入 path 形如 "/auth.v1.AuthService/Sign" 或 "/media.anime.v1.AnimeService/GetByID"。
//
// 命中规则:
//  1. IsKnown: 是否属于任何已知 service (KnownServicePrefixes)
//  2. IsPublic = 已知 + (前缀 allowlist 命中 OR 完整路径后缀命中)
//  3. 未知 path → middleware 跳过验签直接放行, router 自己返 404
type PathClassifier struct {
	prefixes []string
	suffixes []string
}

// NewPathClassifier 构造。
//   - prefixes: 例 ["auth.v1.AuthService/", "media."] (末尾 / 或 . 取决于是 service 级还是 package 级)
//   - suffixes: 完整路径, 例 ["user.v1.UserService/ForgotPassword"]
func NewPathClassifier(prefixes, suffixes []string) *PathClassifier {
	return &PathClassifier{
		prefixes: prefixes,
		suffixes: suffixes,
	}
}

// IsKnown 判断 path 是否属于任何已知下游服务 (用于区分"未授权"与"404 path 不存在")。
func (c *PathClassifier) IsKnown(path string) bool {
	p := strings.TrimPrefix(path, "/")
	for _, prefix := range KnownServicePrefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// IsPublic 判断该 path 是否在公开 allowlist (不需验签)。
func (c *PathClassifier) IsPublic(path string) bool {
	p := strings.TrimPrefix(path, "/")

	// 前缀匹配 (service 级粒度)
	for _, prefix := range c.prefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}

	// 完整路径匹配 (RPC 级粒度, 比如 UserService 里只放行特定几个)
	for _, suffix := range c.suffixes {
		if p == suffix {
			return true
		}
	}

	return false
}
