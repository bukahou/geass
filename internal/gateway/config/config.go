// Package config 是 gateway 服务的运行时配置。
//
// 跟其他服务不同: 无 DB, 无业务参数, 主要是下游服务地址 + CORS + REST 公开 / 受限路径表。
package config

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/bukahou/geass/internal/gateway/account"
	"github.com/bukahou/geass/internal/gateway/authlimit"
	"github.com/bukahou/geass/internal/gateway/contractcheck"
	"github.com/bukahou/geass/internal/gateway/sourcelimit"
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
	// 追番与片单 (v2 专用)
	LibraryURL string `env:"GEASS_LIBRARY_GRPC_URL" envDefault:"http://localhost:9007"`

	// ========== 第三方登录: 走哪条 ==========
	//
	// SocialLogin 三个浏览器地址归谁处理: akasha = 网关自己跟外部的 akasha 往返 (下面那一组配置);
	// kernel = 原样转发给 user 服务, 由它内置的身份内核直连 Google。别的写法启动失败。
	SocialLogin account.SocialLoginMode `env:"GEASS_GATEWAY_SOCIAL_LOGIN" envDefault:"akasha"`

	// ========== 第三方登录 (akasha) ==========
	//
	// 全部留空时不注册 /api/auth/oidc/* 端点 —— 让"没配置"与"配置错了"
	// 在启动时就区分开, 而不是等用户点了按钮才 500。
	//
	// AkashaIssuer 中枢的 issuer, 例如 https://akasha.bukahou.com。
	// 启动时会试着拉它的 discovery 文档; 拉不到只记 WARN, 之后按需重试 (不阻塞网关启动)。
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
	// AkashaCookieSecure 生产必须 true。⛔ 无缺省值: 每个部署显式设 (本地 http 开发为 false, 见 geass.env)。
	AkashaCookieSecure bool `env:"GEASS_AKASHA_COOKIE_SECURE,required"`
	// FrontendBaseURL 登录完成后把浏览器送回哪个前端, 例如 https://geass.bukahou.com。
	// token 以 URL fragment 形式带过去 —— fragment 永远不发给服务器。
	FrontendBaseURL string `env:"GEASS_FRONTEND_BASE_URL" envDefault:"http://localhost:3000"`

	// ========== CORS ==========
	// 允许的前端 origin (逗号分隔), e.g. "https://geass.bukahou.com,http://localhost:3000"
	// ⛔ 无缺省值、不接受 "*": 原先缺省 "*" 等于对任何站点放行; 每个部署写清自己的前端 (LoadConfig 校验格式)。
	CORSAllowedOrigins string `env:"GEASS_GATEWAY_CORS_ORIGINS,required,notEmpty"`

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
	//   login/register/forgot/reset/setup-password/options/oidc/federation → 不需要身份
	//   refresh/logout                   → 凭证在 body 里 (access token 按定义已过期)
	//   sessions                         → ⛔ 靠 x-user-id + sid claim, 必须登录
	//
	// ⚠️ 集群 ConfigMap (config 仓 clusters/requiem/apps/geass/prod/config.yaml)
	// 【覆盖】这个默认值 —— 改这里必须同步改那里, 否则生产行为不变。
	RESTPublicPrefixes string `env:"GEASS_GATEWAY_REST_PUBLIC_PREFIXES" envDefault:"/api/auth/oidc,/api/auth/federation"`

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
	//
	// ⭐ 免登录的登录接口写在代码里 (publicAuthPaths): 哪个接口自带凭证是接口自己的事, 不随部署变; 部署里另抄一份的话,
	// 新加的接口在每个环境都要先改配置才通。这一项只用来【另外】放行别的路径, 平时留空。
	RESTPublicPaths string `env:"GEASS_GATEWAY_REST_PUBLIC_PATHS"`
	// 成人内容: 需登录 + 具备 content:adult 权限。
	//
	// ⚠️ 环境变量名保持 ..._ROLE_PREFIXES 不变 —— 改名要同步改集群配置,
	// 而那是一次可以单独做的事。⛔ 不要在一次已经很大的改动里顺手加一个
	// "配置改了但忘了同步"的失败点。
	//
	// ⭐ 哪几类是私密登记在 internal/mediatype, 每一类的路径都要在这里;
	// 少了哪条, 启动时记 ERROR (见 middleware.OpenPrivatePaths)。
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
	RESTRolePrefixes string `env:"GEASS_GATEWAY_REST_ROLE_PREFIXES" envDefault:"/api/v2/browse/av,/api/v2/browse/uraanime,/api/v2/browse/threed,/api/v2/browse/clip,/api/v2/browse/voice"`
	// 可选登录 (免登录浏览, 用户 2026-10-11 裁定): 【没带】Authorization 就当访客放行 (不注入身份);
	// 带了就与其它路径一样验签 —— token 过期 / 无效照样 401, ⛔ 不降级成访客
	// (降级的话, 登录用户在 token 过期那一刻会悄悄丢掉收藏态 / 私密内容, 且没有任何报错)。
	//
	// ⭐ 成人 / admin 前缀【优先】: 命中它们的路径即使也在这里, 仍要求登录 (见 rest_auth isOptionalAuth)。
	// ⭐ 访客等于"没有任何权限": 类型写在路径参数 / 查询参数里的端点 (detail / recent / tags / by-facet)
	//    由 handler 内的 RequireAdult 挡住, 片库 / 搜索按权限出段, 见 v2/shared/perm.go。
	// ⚠️ 集群 ConfigMap 不覆盖此项 (用代码默认值); 将来覆盖时三项都要带上。
	RESTOptionalAuthPrefixes string `env:"GEASS_GATEWAY_REST_OPTIONAL_AUTH_PREFIXES" envDefault:"/api/v2/browse,/api/v2/detail,/api/v2/search"`
	// 管理后台: 需登录 + 具备 user:manage。下游 user / admin 服务再 requireAdmin 兜底。
	// ⚠️ 部署要覆盖此项时必须带上 /api/v2/admin, 否则管理接口只剩下游一道门。
	RESTAdminPrefixes string `env:"GEASS_GATEWAY_REST_ADMIN_PREFIXES" envDefault:"/api/v2/admin"`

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
	//	"none"           不启用 (退化成只靠 access TTL 兜底)
	//	"redis"          单实例
	//	"redis-sentinel" Sentinel 高可用 (生产)
	//
	// ⛔ 无缺省值: 每个部署显式设, 缺了启动失败。
	RevocationStore string `env:"GEASS_GATEWAY_REVOCATION_STORE,required,notEmpty"`

	RevocationRedisURL       string   `env:"GEASS_GATEWAY_REVOCATION_REDIS_URL"       envDefault:"redis://localhost:6379/0"`
	RevocationRedisMaster    string   `env:"GEASS_GATEWAY_REVOCATION_REDIS_MASTER_NAME" envDefault:"geass-redis"`
	RevocationRedisSentinels []string `env:"GEASS_GATEWAY_REVOCATION_REDIS_SENTINEL_ADDRS" envSeparator:","`
	RevocationRedisDB        int      `env:"GEASS_GATEWAY_REVOCATION_REDIS_DB"        envDefault:"0"`

	// RevocationKeyPrefix ⚠️ 必须与 user 服务【完全一致】——
	// 一边写 "geass:revoke:" 另一边读 "geass:rev:", 症状是
	// "吊销永远不生效", 而且两边各自看都健康。
	RevocationKeyPrefix string `env:"GEASS_REVOCATION_KEY_PREFIX" envDefault:"geass:revoke:"`

	// TestRoutesEnabled 开放验证可观测性用的测试接口 (internal/gateway/testroutes, 全部在 /debug/ 下)。
	// 默认关: 没设的部署里这些路径都是 404。只有测试环境才设 true。
	TestRoutesEnabled bool `env:"GEASS_GATEWAY_TEST_ROUTES_ENABLED" envDefault:"false"`

	// 请求体上限 (字节), 契约里没有上传类接口。普通接口按填满的组合筛选定 (见 body_limits_test.go);
	// 后台接口 (RESTAdminPrefixes 之下) 改简介时一次带着原文与新文, 另给一档。
	MaxRequestBody      int64 `env:"GEASS_GATEWAY_MAX_REQUEST_BODY" envDefault:"16384"`
	MaxAdminRequestBody int64 `env:"GEASS_GATEWAY_MAX_ADMIN_REQUEST_BODY" envDefault:"1048576"`

	// RequestTimeout 每个请求的处理时限: 到点取消下游 RPC 与数据库调用。
	RequestTimeout time.Duration `env:"GEASS_GATEWAY_REQUEST_TIMEOUT" envDefault:"30s"`

	// ContractCheck 按 OpenAPI 契约校验 v2 请求: off 不校验 / log 照常处理、只留日志 (event=gateway.contract_violation) /
	// enforce 留日志并回 400。别的写法启动失败。
	ContractCheck contractcheck.Mode `env:"GEASS_GATEWAY_CONTRACT_CHECK" envDefault:"log"`

	// SearchPerMinute / SearchBurst 同一个人 (没登录的按来源 IP) 平均每分钟最多搜几次、一口气最多连着搜几次。
	// 默认值按边打字边搜定: 客户端停约 0.3 秒就搜一次, 一直慢慢打字约每秒 2 至 3 次, 不能碰到上限。
	// 每个网关副本各数各的 (见 keywordguard.NewGuard)。
	SearchPerMinute int `env:"GEASS_GATEWAY_SEARCH_PER_MINUTE" envDefault:"180"`
	SearchBurst     int `env:"GEASS_GATEWAY_SEARCH_BURST" envDefault:"60"`

	// ========== 登录相关接口的按来源限频率 (见 authlimit) ==========
	//
	// 写成「每分钟几次/最多连着几次」, 每组单独计, 每个网关副本各数各的。
	// ⚠️ 一个来源不等于一个人: 公司、学校、运营商的出口后面有很多真实用户, 定得太低会挡住他们。
	LimitLogin        sourcelimit.Quota `env:"GEASS_GATEWAY_LIMIT_LOGIN" envDefault:"60/60"`
	LimitRegistration sourcelimit.Quota `env:"GEASS_GATEWAY_LIMIT_REGISTRATION" envDefault:"20/20"`
	LimitRecovery     sourcelimit.Quota `env:"GEASS_GATEWAY_LIMIT_RECOVERY" envDefault:"20/20"`
	// 点一次第三方登录经过两个地址, 所以是 60 次登录
	LimitSocialStart sourcelimit.Quota `env:"GEASS_GATEWAY_LIMIT_SOCIAL_START" envDefault:"120/120"`
}

// LoadConfig 从环境变量解析 Config。
func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 gateway 配置失败: %w", err)
	}
	// 限量配成 0 或负数等于关掉保护, ⛔ 不静默接受
	if cfg.MaxRequestBody <= 0 || cfg.MaxAdminRequestBody <= 0 || cfg.RequestTimeout <= 0 {
		return cfg, fmt.Errorf("GEASS_GATEWAY_MAX_REQUEST_BODY / GEASS_GATEWAY_MAX_ADMIN_REQUEST_BODY / GEASS_GATEWAY_REQUEST_TIMEOUT 必须为正数")
	}
	if cfg.SearchPerMinute <= 0 || cfg.SearchBurst <= 0 {
		return cfg, fmt.Errorf("GEASS_GATEWAY_SEARCH_PER_MINUTE / GEASS_GATEWAY_SEARCH_BURST 必须为正数")
	}
	if err := validateOrigins(cfg.CORSOrigins()); err != nil {
		return cfg, fmt.Errorf("GEASS_GATEWAY_CORS_ORIGINS: %w", err)
	}
	return cfg, nil
}

// validateOrigins 要求每一项都是完整的 origin (scheme://host[:port]), 不接受 "*" 与带路径的写法:
// 写错的 origin 不会报错, 只会让那个前端的跨域请求全部失败, 所以在启动时就拦下。
func validateOrigins(origins []string) error {
	if len(origins) == 0 {
		return fmt.Errorf("至少要有一个 origin")
	}
	for _, o := range origins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return fmt.Errorf("%q 不是合法的 origin (形如 https://geass.bukahou.com, 不能是 \"*\" 或带路径)", o)
		}
	}
	return nil
}

// CORSOrigins 解析逗号分隔的 origin 配置 (合法性由 LoadConfig 校验)。
func (c Config) CORSOrigins() []string {
	parts := strings.Split(c.CORSAllowedOrigins, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// AuthQuotas 登录相关接口各组的额度。
func (c Config) AuthQuotas() authlimit.Quotas {
	return authlimit.Quotas{
		Login: c.LimitLogin, Registration: c.LimitRegistration, Recovery: c.LimitRecovery, SocialStart: c.LimitSocialStart,
	}
}

// RESTPublicPrefixList 解析 REST 公开前缀 (放行, 不验签)。
func (c Config) RESTPublicPrefixList() []string {
	return splitCommaList(c.RESTPublicPrefixes)
}

// publicAuthPaths 不用登录的登录接口, 判据见 RESTPublicPrefixes 的说明。
// ⚠️ scripts/sync_auth_paths.py 从这里读, 给契约标上「不带令牌」; 改了要重新跑它。
var publicAuthPaths = []string{
	"/api/auth/login",
	"/api/auth/register",
	"/api/auth/register/send-code",
	"/api/auth/forgot-password",
	"/api/auth/reset-password",
	"/api/auth/setup-password",
	"/api/auth/options",
	"/api/auth/refresh",
	"/api/auth/logout",
}

// RESTPublicPathList 免认证的精确路径: 代码里的那几条, 加上配置另外放行的。
func (c Config) RESTPublicPathList() []string {
	return append(slices.Clone(publicAuthPaths), splitCommaList(c.RESTPublicPaths)...)
}

// RESTRolePrefixList 解析成人内容前缀 (登录 + content:adult)。
func (c Config) RESTRolePrefixList() []string {
	return splitCommaList(c.RESTRolePrefixes)
}

// RESTAdminPrefixList 解析 admin 前缀 (登录 + user:manage)。
func (c Config) RESTAdminPrefixList() []string {
	return splitCommaList(c.RESTAdminPrefixes)
}

// RESTOptionalAuthPrefixList 解析可选登录前缀 (没带 token = 访客)。
func (c Config) RESTOptionalAuthPrefixList() []string {
	return splitCommaList(c.RESTOptionalAuthPrefixes)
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
