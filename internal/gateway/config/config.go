// Package config 是 gateway 服务的运行时配置。
//
// 跟其他服务不同: 无 DB, 无业务参数, 主要是 5 个下游服务地址 + CORS + 公开 path allowlist。
package config

import (
	"fmt"
	"strings"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// ========== 基础 ==========
	HTTPPort   string `env:"GEASS_GATEWAY_HTTP_PORT"   envDefault:":8080"`
	ServerKind string `env:"GEASS_GATEWAY_SERVER_KIND" envDefault:"nethttp"`

	// ========== 下游服务地址 ==========
	AuthURL     string `env:"GEASS_AUTH_GRPC_URL"     envDefault:"http://localhost:9000"`
	UserURL     string `env:"GEASS_USER_GRPC_URL"     envDefault:"http://localhost:9001"`
	MediaURL    string `env:"GEASS_MEDIA_GRPC_URL"    envDefault:"http://localhost:9002"`
	HistoryURL  string `env:"GEASS_HISTORY_GRPC_URL"  envDefault:"http://localhost:9003"`
	FavoriteURL string `env:"GEASS_FAVORITE_GRPC_URL" envDefault:"http://localhost:9004"`

	// ========== CORS ==========
	// 允许的前端 origin (逗号分隔), e.g. "https://geass.bukahou.com,http://localhost:3000"
	CORSAllowedOrigins string `env:"GEASS_GATEWAY_CORS_ORIGINS" envDefault:"*"`

	// ========== Public Path Allowlist ==========
	// 不需要验签的 Connect service 前缀 (逗号分隔)。
	// gateway middleware 命中前缀直接放行, 不调 auth.Verify。
	//
	// 默认包含:
	//   - auth.v1.AuthService.*    (Verify/Sign 自身, 防循环验签)
	//   - user.v1.AuthService.*    (Login/Register/Logout/Refresh, 未登录)
	//   - media.*                  (所有资源浏览公开)
	//   - tag.v1.TagService.*      (标签字典公开)
	//
	// user.v1.UserService 中 4 个未登录 RPC (ForgotPassword/ResetPassword/VerifyEmail/SendVerifyEmail)
	// 走 path 后缀 allowlist (见 PublicPathSuffixes)。
	// 注: 前缀格式跟 Connect path 一致, "<service>/" 分隔 service 和 method。
	// 例: "user.v1.AuthService/" 匹配所有 "user.v1.AuthService/<Method>"
	// "media." 一条前缀覆盖所有 media 资源 (含 anime/drama/av/uraanime/album/tag)
	PublicServicePrefixes string `env:"GEASS_GATEWAY_PUBLIC_PREFIXES" envDefault:"auth.v1.AuthService/,user.v1.AuthService/,media."`

	// 完整路径后缀 allowlist (针对个别 UserService RPC 未登录可用)
	PublicPathSuffixes string `env:"GEASS_GATEWAY_PUBLIC_SUFFIXES" envDefault:"user.v1.UserService/ForgotPassword,user.v1.UserService/ResetPassword,user.v1.UserService/VerifyEmail"`

	// ========== REST (/api/*) 鉴权分类 ==========
	// 三类: 公开前缀 (放行) / 需角色前缀 (登录 + role>=RESTMinRole) / 其余默认需登录。
	// 安全默认: 不在公开列表的 /api/* 一律需登录, 新加认证端点自动受保护。
	RESTPublicPrefixes string `env:"GEASS_GATEWAY_REST_PUBLIC_PREFIXES" envDefault:"/api/anime,/api/drama,/api/album,/api/tracks,/api/tags,/api/auth"`
	// 成人内容: 需登录 + role>=RESTMinRole
	RESTRolePrefixes string `env:"GEASS_GATEWAY_REST_ROLE_PREFIXES" envDefault:"/api/av,/api/uraanime,/api/threed,/api/clip"`
	RESTMinRole      int    `env:"GEASS_GATEWAY_REST_MIN_ROLE" envDefault:"2"`
	// admin 后台 (人员管理): 需登录 + role>=RESTAdminMinRole。下游 user.UserService 再 requireAdmin 兜底。
	RESTAdminPrefixes string `env:"GEASS_GATEWAY_REST_ADMIN_PREFIXES" envDefault:"/api/admin"`
	RESTAdminMinRole  int    `env:"GEASS_GATEWAY_REST_ADMIN_MIN_ROLE" envDefault:"3"`
}

// LoadConfig 从环境变量解析 Config。
func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 gateway 配置失败: %w", err)
	}
	return cfg, nil
}

// CORSOrigins 解析逗号分隔的 origin 配置。
func (c Config) CORSOrigins() []string {
	if c.CORSAllowedOrigins == "" || c.CORSAllowedOrigins == "*" {
		return []string{"*"}
	}
	parts := strings.Split(c.CORSAllowedOrigins, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// PublicPrefixList 解析逗号分隔的 service 前缀 allowlist。
func (c Config) PublicPrefixList() []string {
	return splitCommaList(c.PublicServicePrefixes)
}

// PublicSuffixList 解析逗号分隔的 path 后缀 allowlist。
func (c Config) PublicSuffixList() []string {
	return splitCommaList(c.PublicPathSuffixes)
}

// RESTPublicPrefixList 解析 REST 公开前缀 (放行, 不验签)。
func (c Config) RESTPublicPrefixList() []string {
	return splitCommaList(c.RESTPublicPrefixes)
}

// RESTRolePrefixList 解析 REST 需角色前缀 (登录 + role>=RESTMinRole)。
func (c Config) RESTRolePrefixList() []string {
	return splitCommaList(c.RESTRolePrefixes)
}

// RESTAdminPrefixList 解析 REST admin 前缀 (登录 + role>=RESTAdminMinRole)。
func (c Config) RESTAdminPrefixList() []string {
	return splitCommaList(c.RESTAdminPrefixes)
}

func splitCommaList(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
