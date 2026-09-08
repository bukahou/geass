// Package config 是 gateway 服务的运行时配置。
//
// 跟其他服务不同: 无 DB, 无业务参数, 主要是 5 个下游服务地址 + CORS + 公开 path allowlist。
package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// ========== 基础 ==========
	HTTPPort   string `env:"GEASS_GATEWAY_HTTP_PORT"   envDefault:":8080"`
	ServerKind string `env:"GEASS_GATEWAY_SERVER_KIND" envDefault:"nethttp"`

	// ========== 下游服务地址 ==========
	AuthURL     string `env:"GEASS_AUTH_GRPC_URL"     envDefault:"http://localhost:9000"`
	UserURL     string `env:"GEASS_USER_GRPC_URL"     envDefault:"http://localhost:9001"`
	AdminURL    string `env:"GEASS_ADMIN_GRPC_URL"    envDefault:"http://localhost:9006"`
	MediaURL    string `env:"GEASS_MEDIA_GRPC_URL"    envDefault:"http://localhost:9002"`
	HistoryURL  string `env:"GEASS_HISTORY_GRPC_URL"  envDefault:"http://localhost:9003"`
	FavoriteURL string `env:"GEASS_FAVORITE_GRPC_URL" envDefault:"http://localhost:9004"`
	// ⚠️ 9006 —— 9005 是 gateway 自己的 gRPC 端口。
	DiaryURL string `env:"GEASS_DIARY_GRPC_URL" envDefault:"http://localhost:9006"`

	// ========== 第三方登录 (akasha) ==========
	//
	// 全部留空时不注册 /api/auth/oidc/* 端点 —— 让"没配置"与"配置错了"
	// 在启动时就区分开, 而不是等用户点了按钮才 500。
	//
	// AkashaIssuer 中枢的 issuer, 例如 https://akasha.bukahou.com。
	// 启动时会拉它的 discovery 文档, 拉不到即启动失败。
	AkashaIssuer string `env:"GEASS_AKASHA_ISSUER"`
	// AkashaClientID / AkashaClientSecret 在 akasha 处注册得到。
	// geass 是 confidential client: 换票在服务端完成, secret 不经过浏览器。
	AkashaClientID     string `env:"GEASS_AKASHA_CLIENT_ID"`
	AkashaClientSecret string `env:"GEASS_AKASHA_CLIENT_SECRET"`
	// AkashaRedirectURL 必须与 akasha 那边登记的回调【逐字一致】——
	// 差一个字符就会被它的白名单拒绝 (那道白名单正是防开放重定向的关键)。
	AkashaRedirectURL string `env:"GEASS_AKASHA_REDIRECT_URL" envDefault:"http://localhost:8080/api/auth/oidc/callback"`
	// AkashaCookieSecret 登录流程状态 cookie 的签名密钥 (会经 HKDF 派生)。
	// 建议 32 字节以上随机串; 与 akasha 那边的 salt 无关, 各自独立。
	AkashaCookieSecret string `env:"GEASS_AKASHA_COOKIE_SECRET"`
	// AkashaCookieSecure 生产必须 true。
	AkashaCookieSecure bool `env:"GEASS_AKASHA_COOKIE_SECURE" envDefault:"false"`
	// FrontendBaseURL 登录完成后把浏览器送回哪个前端, 例如 https://geassv3.bukahou.com。
	// token 以 URL fragment 形式带过去 —— fragment 永远不发给服务器。
	FrontendBaseURL string `env:"GEASS_FRONTEND_BASE_URL" envDefault:"http://localhost:3000"`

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
	// 三类: 公开前缀 (放行) / 受限前缀 (登录 + 具备对应权限) / 其余默认需登录。
	// 安全默认: 不在公开列表的 /api/* 一律需登录, 新加认证端点自动受保护。
	//
	// ⚠️⚠️ 这里【逐个端点列出 /api/auth 下的公开路径】, ⛔ 不写成 "/api/auth"。
	//
	// 前缀匹配意味着一条 "/api/auth" 会把【整个子树】变成公开 —— 于是上面那句
	// "新加认证端点自动受保护" 在这个子树里【不成立】。2026-09-05 就是这样:
	// 批次二新加的 /api/auth/sessions 需要登录, 却因为落在公开子树里从未被验签,
	// 下游拿不到 x-user-id 而 401。表现是 fail-closed (功能坏, 不是漏洞),
	// 但下一个端点未必这么走运 —— 一个"读取 x-user-id 就返回数据"的端点
	// 放在这里, 就是无鉴权数据泄漏。
	//
	// ⭐ 判据: 一个端点能公开, 当且仅当它【自带凭证或不需要身份】:
	//   login/register/forgot/reset/oidc → 不需要身份
	//   refresh/logout                   → 凭证在 body 里 (access token 按定义已过期)
	//   sessions                         → ⛔ 靠 x-user-id + sid claim, 必须登录
	//
	// ⚠️ 集群 ConfigMap (config 仓 clusters/requiem/apps/geass/prod/config.yaml)
	// 【覆盖】这个默认值 —— 改这里必须同步改那里, 否则生产行为不变。
	RESTPublicPrefixes string `env:"GEASS_GATEWAY_REST_PUBLIC_PREFIXES" envDefault:"/api/anime,/api/drama,/api/movie,/api/albums,/api/tracks,/api/auth/oidc"`

	// RESTPublicPaths 免认证的【精确路径】—— 路径必须完全相等才放行。
	//
	// ⭐⭐ 为什么要有这张表, 而不是继续往 RESTPublicPrefixes 里加
	//
	// 前缀匹配的失败方向是【反】的: 忘记登记的新端点会【放弃认证】而不是要求认证。
	// 生产实测 (2026-09-06): /api/auth/login-anything 返回 404 而不是 401 ——
	// 404 说明它已经穿过了认证中间件, 只是路由层没这个端点。
	//
	// ⚠️ 这不是理论风险, 两个宿主各撞过一次:
	//   · melete 阶段 4 的第一个新端点是 /auth/password/change, 而它清单里有
	//     /auth/password ⇒ 若还是前缀匹配, 改密端点会变成公开的 (任何人改任何人密码)。
	//   · 本仓批次四加的 /api/auth/register/send-code 免认证是【对的】, 但它免认证的
	//     原因不是有人登记了它, 而是恰好落在 /api/auth/register 前缀下 —— 同一形状,
	//     只是这次运气好撞对了方向。下一个 /api/auth/register/verify-status 之类就不一定。
	//
	// ⛔ #49 收窄的是【清单】(数据), 这次改的是【匹配方式】(形状)。
	//    数据会被下一个人加回来, 形状不会。
	//
	// ⭐ 与 pkg/localauth 的纪律一致: 那边的 Admission 早就定了「只支持精确匹配与
	//    单个 *, 不做部分通配」, 理由是「匹配器是安全 bug 的产地」。网关这边一直没跟上。
	RESTPublicPaths string `env:"GEASS_GATEWAY_REST_PUBLIC_PATHS" envDefault:"/api/auth/login,/api/auth/register,/api/auth/register/send-code,/api/auth/forgot-password,/api/auth/reset-password,/api/auth/refresh,/api/auth/logout"`
	// 成人内容: 需登录 + 具备 content:adult 权限。
	//
	// ⚠️ 环境变量名保持 ..._ROLE_PREFIXES 不变 —— 改名要同步改集群配置,
	// 而那是一次可以单独做的事。⛔ 不要在一次已经很大的改动里顺手加一个
	// "配置改了但忘了同步"的失败点。
	//
	// ⭐ v2 (/api/v2/...) 的成人前缀也在这里 —— 与 internal/gateway/v2/browse
	// 的 adultTypes 表【必须一致】。⛔ 改一处必须改两处。
	//
	// ⚠️⚠️ 前缀门禁【覆盖不到】v2 的 /api/v2/browse/by-facet:
	// 它把 mediaType 写在查询参数里, 路径与非成人请求完全相同。
	// 那一个端点的门禁在 handler 里 (facet.go 开头), ⛔ 不要因为"这里已经列了
	// 四个成人前缀"就以为 v2 的成人内容都被这张表挡住了。
	//
	// ⭐ v2 【整棵子树都需登录】—— RESTPublicPrefixes / RESTPublicPaths 里
	// 都没有 /api/v2, 于是它落到"其余一律需登录"。这是有意的:
	// v2 的每个端点都为登录后的客户端设计 (片库按权限出段、搜索按权限出组),
	// 匿名访问拿到的会是一个【看起来内容很少】的库, 那比 401 更难排查。
	RESTRolePrefixes string `env:"GEASS_GATEWAY_REST_ROLE_PREFIXES" envDefault:"/api/av,/api/uraanime,/api/threed,/api/clip,/api/v2/browse/av,/api/v2/browse/uraanime,/api/v2/browse/threed,/api/v2/browse/clip"`
	// admin 后台 (人员管理): 需登录 + 具备 user:manage。下游 user 服务再 requireAdmin 兜底。
	RESTAdminPrefixes string `env:"GEASS_GATEWAY_REST_ADMIN_PREFIXES" envDefault:"/api/admin"`

	// ========== 吊销纪元 (批次三 D1) ==========
	//
	// ⭐ 让"改密 / 封禁 / 强制登出"对【已签发的 access token】立即生效。
	//
	// 没有它, access token 在签发后的 TTL 内(默认 900 秒)始终有效 ——
	// 一个刚被封禁的人可以继续用 15 分钟。refresh 侧不受影响(§7.7 立即拦),
	// 但那要等到客户端下一次刷新。
	//
	// ⚠️ 判定发生在【每一个已登录请求】上, 成本是一次内网 Redis GET。
	// ⛔ Redis 不可用时 fail-open(放行) —— fail-closed 等于
	// "Redis 抖动 = 全站掉线", 违反 pkg/cache 立的第一条约束。
	// 降级会打 WARN event=session.revocation_check_unavailable, 可聚合告警。
	//
	//	"none"           不启用 (默认, 退化成只靠 access TTL 兜底)
	//	"redis"          单实例
	//	"redis-sentinel" Sentinel 高可用 (生产)
	RevocationStore string `env:"GEASS_GATEWAY_REVOCATION_STORE" envDefault:"none"`

	RevocationRedisURL       string   `env:"GEASS_GATEWAY_REVOCATION_REDIS_URL"       envDefault:"redis://localhost:6379/0"`
	RevocationRedisMaster    string   `env:"GEASS_GATEWAY_REVOCATION_REDIS_MASTER_NAME" envDefault:"geass-redis"`
	RevocationRedisSentinels []string `env:"GEASS_GATEWAY_REVOCATION_REDIS_SENTINEL_ADDRS" envSeparator:","`
	RevocationRedisDB        int      `env:"GEASS_GATEWAY_REVOCATION_REDIS_DB"        envDefault:"0"`

	// RevocationKeyPrefix ⚠️ 必须与 user 服务【完全一致】——
	// 一边写 "geass:revoke:" 另一边读 "geass:rev:", 症状是
	// "吊销永远不生效", 而且两边各自看都健康。
	RevocationKeyPrefix string `env:"GEASS_REVOCATION_KEY_PREFIX" envDefault:"geass:revoke:"`

	// RevocationTTL ⚠️ 必须 >= access token TTL, 并留余量应对时钟偏差。
	//
	// ⛔ 设得比 access TTL 短是一个真实的安全缺口: 纪元先过期,
	// 而那些本该被拒的 token 还活着 —— 它们会【复活】。
	// 默认 1h 覆盖 900s 的 access TTL 还有 3 倍余量。
	RevocationTTL time.Duration `env:"GEASS_REVOCATION_TTL" envDefault:"1h"`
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

// RESTPublicPathList 免认证的精确路径。
func (c Config) RESTPublicPathList() []string {
	return splitCommaList(c.RESTPublicPaths)
}

// RESTRolePrefixList 解析成人内容前缀 (登录 + content:adult)。
func (c Config) RESTRolePrefixList() []string {
	return splitCommaList(c.RESTRolePrefixes)
}

// RESTAdminPrefixList 解析 admin 前缀 (登录 + user:manage)。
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
