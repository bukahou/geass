package middleware

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/gokit/localauth"
)

// RESTAuthMiddleware 是 /api/* (对外 REST BFF) 的验签 + 角色中间件。
//
// 网关唯一的验签中间件 (旧的 Connect 验签中间件已随透传路由于 2026-09-30 删除), 按 REST 路径前缀分类:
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
	publicPaths    map[string]struct{} // ⭐ 精确匹配, 绝大多数端点在这里
	publicPrefixes []string            // ⚠️ 显式声明的少数前缀例外 (资源族)
	adultPrefixes  []string
	adminPrefixes  []string
	// optionalPrefixes 可选登录: 没带 token 当访客放行 (见 WithOptionalAuthPrefixes)
	optionalPrefixes []string
	logger           *slog.Logger

	// revocation 判定 access token 是否已被吊销 (改密 / 封禁 / 强制登出)。
	//
	// ⚠️ 永远非 nil —— 未配置时是一个"永远放行"的判定器。
	// ⛔ 不用 `if != nil` 分支: 那会让本地跑到的路径与生产不同,
	// 而这是 pkg/cache 的 doc 早就写明的教训。
	revocation *localauth.RevocationChecker
}

// RESTAuthOption 配置中间件。
type RESTAuthOption func(*RESTAuthMiddleware)

// WithRevocationChecker 启用吊销纪元判定 (批次三 D1)。
func WithRevocationChecker(c *localauth.RevocationChecker) RESTAuthOption {
	return func(m *RESTAuthMiddleware) {
		if c != nil {
			m.revocation = c
		}
	}
}

// WithOptionalAuthPrefixes 设置可选登录前缀: 请求【没带】Authorization 时当访客放行 (不注入任何身份),
// 带了就照常验签。⭐ 成人 / admin 前缀优先 —— 同时命中时仍要求登录。
func WithOptionalAuthPrefixes(prefixes []string) RESTAuthOption {
	return func(m *RESTAuthMiddleware) { m.optionalPrefixes = prefixes }
}

// NewRESTAuth 构造 REST 验签中间件。
func NewRESTAuth(
	authClient client.AuthClient,
	permClient client.PermissionClient,
	publicPaths []string,
	publicPrefixes, adultPrefixes, adminPrefixes []string,
	logger *slog.Logger,
	opts ...RESTAuthOption,
) *RESTAuthMiddleware {
	if logger == nil {
		logger = slog.Default()
	}
	m := &RESTAuthMiddleware{
		authClient:     authClient,
		permClient:     permClient,
		publicPaths:    toSet(publicPaths),
		publicPrefixes: publicPrefixes,
		adultPrefixes:  adultPrefixes,
		adminPrefixes:  adminPrefixes,
		logger:         logger,
		// ⭐ 默认"永远放行" —— 未接 Redis 的部署退化成只靠 access TTL 兜底,
		// 与本特性上线前一致。
		revocation: localauth.NewRevocationChecker(nil),
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

// Handler 包装 next (net/http middleware)。
func (m *RESTAuthMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// 0. ⛔⛔ 剥离全部"网关注入的可信身份"头。
		//
		// 这几个头的语义是【网关验签后注入的】, 客户端不得携带。
		// 而 HTTP 头是客户端完全可控的输入 —— 不剥离的话, 一个
		// `X-User-Permissions: *` 就会原样透传到下游, 而下游【信它】。
		//
		// ⚠️ 必须在【公开前缀判断之前】做, 理由有两条:
		//   ① 公开路径也会走到下游 (media 浏览要透传 metadata)
		//   ② 未命中受限前缀的已登录路径【不会】注入权限头, 于是
		//      "不注入" 就等于 "原样保留客户端发来的值"
		//
		// ⛔ 「只在要注入时才 Set」是不够的 —— 那是本文件 2026-09-05 引入的缺口:
		// 当时的注释写着"下游看到的是缺失, 而缺失会被 fail-closed 拒绝"。
		// 那句话是错的: 不是缺失, 是【攻击者可控】。
		// fail-closed 防的是"没有", 防不了"有一个伪造的"。
		//
		// ⚠️ 而那句错误的注释比缺口本身更危险 —— 它会让下一个人相信这里已经
		// 安全了, 从而放心地在别处读这个头。所以修法必须是【无条件剥离】,
		// 而不是"在更多地方记得注入"。
		r.Header.Del(MetadataKeyUserID)
		r.Header.Del(MetadataKeyPermissions)
		r.Header.Del(MetadataKeyUsername)
		r.Header.Del(MetadataKeySessionID)
		// 旧头。前端与下游尚未全部改完期间它仍可能被读到, 一并剥离。
		r.Header.Del(legacyMetadataKeyRole)

		// 1. 公开端点 → 直接放行。
		//    ⭐ 先查【精确集合】, 再查【显式前缀】—— 顺序无关正确性, 但精确表是主路径:
		//    忘记登记的新端点会落到下面的"一律需登录", 而不是被某个前缀顺手放行。
		if m.isPublic(path) {
			next.ServeHTTP(w, r)
			return
		}

		auth := r.Header.Get(AuthHeaderName)

		// 1.5 可选登录 + 没带 token → 访客放行 (免登录浏览公开内容)。
		//     ⚠️ 判据是"有没有带 Authorization 头", ⛔ 不是"token 验不验得过":
		//     带了坏 token 的请求继续往下走、拿到 401, 客户端据此刷新 —— 不悄悄降级成访客。
		//     身份头在第 0 步已剥离, 所以下游看到的是"没有用户"。
		if auth == "" && m.isOptionalAuth(path) {
			next.ServeHTTP(w, r)
			return
		}

		// 2. 其余一律需登录: 提取 + 验 accessToken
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
			// ⭐ 走到这里是验签【调用】失败 (auth 不可达 / 超时 / 内部错误), ⛔ 不是凭据问题。
			//
			// ⚠️ 2026-10-20 之前这里回 401。而两端客户端收到 401 都会去续期、续期失败就清登录态
			// (web request.ts / iOS SessionAuthority) —— 于是 auth 一次抖动 (滚动发布 / Pod 被驱逐)
			// 期间发过请求的每台已登录设备都被登出。回 503: 客户端当普通失败处理 (可重试),
			// 登录态保留, 不触发续期。
			//
			// ⚠️ 可选登录路径同样回 503, ⛔ 不降级成访客 —— 与上面 1.5 的约定一致: 带了 token
			// 就按登录用户处理, 悄悄降级会让私密内容"突然消失"而用户不知道为什么。
			if r.Context().Err() == nil { // 调用方自己走了不是 auth 的问题, 不记
				m.logger.WarnContext(r.Context(), "REST 验签调用失败", "err", err)
			}
			m.deny(w, http.StatusServiceUnavailable, "unavailable", "认证服务暂时不可用, 请稍后重试", false)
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
		// 3.5 ⭐ 吊销纪元判定 (批次三 D1)。
		//
		// ⚠️ 放在【注入 header 之前】—— 这是纵深防御, 不是在修一个当下的漏洞:
		// 拒绝之后本来就不会执行下游。⛔ 但注入完再拒绝, 意味着将来谁在
		// 这两步之间插一个"某些情况下继续往下走"的分支, 就会把一个已吊销
		// 用户的身份原样交给下游 —— 而那种改动看起来完全无害。
		// 放在前面让它无法发生。
		//
		// ⭐ 它覆盖【全部已登录请求】, 而不只是受限前缀。这正是不采用
		// "扩展 GetPermissions 顺路带回"那个方案的原因: 后者只在受限前缀
		// 被调用, /api/history 这类端点覆盖不到 —— 又是一个
		// "看起来做了其实有洞"的形状 (同 #49)。
		if m.revocation.IsRevoked(r.Context(), userID, extractIssuedAt(result.Claims)) {
			// ⚠️ 与"token 过期"用同一个提示 —— ⛔ 不告诉客户端
			// "你是被封禁的"还是"你改过密码", 那是不必要的信息泄漏。
			// canRefresh=true: 让客户端去试一次刷新, 由 §7.7 给出最终结论。
			m.deny(w, http.StatusUnauthorized, "unauthenticated", "token 已失效, 请重新登录", true)
			return
		}

		r.Header.Set(MetadataKeyUserID, userID)
		if username, ok := result.Claims["username"].(string); ok {
			r.Header.Set(MetadataKeyUsername, username)
		}
		// ⭐ sid = 当前请求所属的会话。⚠️ 老 token 没有这个 claim,
		// 此时不注入 —— 下游对"取不到"的处置是: 列表退化(不标当前),
		// 而"登出其它设备"【拒绝】。⛔ 两处刻意不同, 见 extractSessionID。
		if sid, ok := result.Claims["sid"].(string); ok && sid != "" {
			r.Header.Set(MetadataKeySessionID, sid)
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
			perms, active, err := m.permClient.GetPermissions(r.Context(), userID)
			if err != nil {
				// ⛔ 查不到权限时【拒绝】而不是放行。
				// 一次下游故障变成一次越权, 代价远大于一次 503。
				m.logger.WarnContext(r.Context(), "查询用户权限失败, 已按拒绝处理",
					"err", err, "path", path)
				m.deny(w, http.StatusForbidden, "permission_denied", "无法确认权限", false)
				return
			}
			// ⭐ 封禁在受限前缀上【立即生效】—— status 随权限查询顺路回来, 零额外查询。
			//
			// ⚠️ 非受限路径 (收藏/历史) 仍有 ≤ACCESS_TTL 的残留窗口:
			// 那里不查权限, 也就拿不到 status。⛔ 这是【已知限制】而不是缺陷 ——
			// 修它的正确方式不是"每个请求都查一次", 那会把热路径成本加回来。
			// 见 rest_auth_test.go 的 TestRESTAuth_封禁的残留窗口是已知限制。
			if !active {
				m.deny(w, http.StatusForbidden, "permission_denied", "账号不可用", false)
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

// toSet 把切片变成集合。
func toSet(items []string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, it := range items {
		if it != "" {
			m[it] = struct{}{}
		}
	}
	return m
}

// isOptionalAuth 判断 path 是否可选登录。⭐ 成人 / admin 前缀优先: 命中它们就【不是】可选的。
func (m *RESTAuthMiddleware) isOptionalAuth(path string) bool {
	if hasAnyPrefix(path, m.adultPrefixes) || hasAnyPrefix(path, m.adminPrefixes) {
		return false
	}
	return hasAnyPrefix(path, m.optionalPrefixes)
}

// isPublic 判断 path 是否免认证。
//
// ⭐⭐ 精确集合优先, 前缀是【显式声明的例外】—— 这个形状本身就是防御。
//
// 前缀匹配的失败方向是反的: 忘记登记的新端点会【放弃认证】。改成精确为主之后,
// 忘记登记的后果变成"用户抱怨登录了还是 401" —— 几分钟就发现;
// 而漏放行的后果是"端点裸奔" —— 可能几个月没人发现。
// ⛔ 两种失败不对称, 所以默认必须偏向"要求认证"那一侧。
func (m *RESTAuthMiddleware) isPublic(path string) bool {
	if _, ok := m.publicPaths[path]; ok {
		return true
	}
	return hasAnyPrefix(path, m.publicPrefixes)
}

// hasAnyPrefix 判断 path 是否命中任一前缀。
//
// ⚠️ 它【只】该用于显式声明的前缀例外 (资源族, 见 config 的 RESTPublicPrefixes 注释)
// 与权限门禁 (命中只会多查一次权限, 方向安全)。
// ⛔ 不要再拿它做公开豁免的主判定 —— 那正是 2026-09-06 修掉的形状, 见 isPublic。
func hasAnyPrefix(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if p == "" {
			continue
		}
		// ⭐⭐ 命中点必须落在【路径段边界】: path == p, 或 path 以 p+"/" 开头。
		//
		// ⛔ 纯 strings.HasPrefix 的边界是【文本的】, 不是路径段的 ——
		// 于是 "/api/album" 会蒙对 "/api/albums/query"。实测: 那条前缀的 3 个命中
		// 【全部】靠这个巧合, 段边界命中是 0, 而规格里根本没有 /api/album/ 端点。
		//
		// ⚠️ 它今天不开洞(三个专辑端点本来就该公开), 但埋着两个陷阱:
		//   · 有人"顺手规整"成 "/api/album/" 补个斜杠 → 三个端点当场 401
		//   · 反过来, 一条本意只覆盖 /api/x 的前缀会悄悄覆盖 /api/xyz 整棵子树
		// ⭐ 这正是本次修复要消灭的那个形状 —— 只改主判定而留着这一层,
		//   等于把同一个坑搬进了例外表。
		if path == p || strings.HasPrefix(path, strings.TrimSuffix(p, "/")+"/") {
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

// legacyMetadataKeyRole 是已废弃的角色头。
//
// ⚠️ 常量保留【仅供剥离用】—— 权限模型上线后没有任何地方再注入它,
// 但下游若有尚未改完的代码仍可能读它, 而客户端可以伪造。
// ⛔ 删掉这个常量之前, 先确认全仓 (含两个前端与 admin 服务) 都不再读它。
const legacyMetadataKeyRole = "X-User-Role"

// extractIssuedAt 从 claims 取 iat。
//
// ⚠️ 取不到时返回【零值时间】而不是"现在"。
//
// 零值必然早于任何吊销纪元 → 该 token 会被判为已吊销。
// ⛔ 反过来(取不到就当成刚签发)意味着: 谁能构造一个没有 iat 的 token,
// 谁就能绕过全部吊销 —— 而"默认值通向放行"正是本仓反复付代价的形状。
//
// ⚠️ 实践中 iat 一定存在(auth 服务签发时无条件写入), 所以这条分支
// 只在"token 结构异常"时触发, 而那种 token 本来就不该被信任。
func extractIssuedAt(claims map[string]any) time.Time {
	v, ok := claims["iat"]
	if !ok {
		return time.Time{}
	}
	switch n := v.(type) {
	case float64: // JSON 数字解出来是 float64
		return time.Unix(int64(n), 0)
	case int64:
		return time.Unix(n, 0)
	case int:
		return time.Unix(int64(n), 0)
	case json.Number:
		if sec, err := n.Int64(); err == nil {
			return time.Unix(sec, 0)
		}
	}
	return time.Time{}
}
