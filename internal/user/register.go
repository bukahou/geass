// Package user 是 user 服务的顶层装配 (注册 2 个 service handler)。
package user

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/user/api"
	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/mailer"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/internal/user/service"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/gokit/localauth"
)

// Deps 是 Register 的依赖集合 (依赖较多, 用 struct 封装清晰)。
type Deps struct {
	DB         *gorm.DB
	AuthClient client.AuthClient
	Mailer     mailer.Mailer

	// VerificationPepper 6 位验证码的 HMAC 密钥 (批次四)。
	// ⛔ 必填: 缺它验证码流程整个拒绝装配 —— 这是凭证, 不给默认值。
	VerificationPepper []byte
	AuthSvcCfg         service.AuthServiceConfig

	// LoginsKeptFor 登录记录保留多久 (定期清理用的同一个值), 后台登录记录页据此说明能看多久以前的。
	LoginsKeptFor time.Duration

	// PermCache 是权限缓存。⛔ 只有 Redis 一层, 不得在进程内再加 LRU ——
	// 见 service/permission_cache.go 的注释。nil 表示不缓存 (每次查库)。
	PermCache cache.Cache

	// Admission 决定【谁能建号】, 自助注册与联邦 JIT 建号共用同一份。
	// ⛔ 无默认值: 缺它 Register 会报错而不是猜一个 —— 见 NewAuthService。
	Admission localauth.Admission

	// Revocation 吊销纪元 (批次三 D1)。
	//
	// ⚠️ nil = 不启用 —— 改密/封禁只对 refresh 侧立即生效(§7.7),
	// 已签发的 access token 要等 TTL 到期(默认 900 秒)。
	// ⛔ 它与 gateway 那侧【必须用同一个 Redis 与同一个 key 前缀】,
	// 否则一边写一边读不到, 症状是"吊销永远不生效"而两边各自看都健康。
	Revocation *localauth.RevocationChecker

	// BreachChecker 泄露口令检查 (§14)。
	//
	// ⚠️ nil = 不检查(模块内部换成 no-op), 而这【不是错误】——
	// 别的消费者可能不想出网。但 geass 生产是开在线实现的,
	// ⭐ "当前用的是哪个"由启动日志里的 BreachKind() 体现,
	// 因为 no-op 那一侧不该每请求刷日志。
	BreachChecker localauth.BreachChecker
}

// Register 装配 user 服务 (2 个 Connect handler) 并注册到 mux。
func Register(mux *http.ServeMux, d Deps) error {
	// Repository 层
	userRepo := repository.NewUserRepository(d.DB)
	sessionRepo := repository.NewSessionRepository(d.DB)
	settingRepo := repository.NewSettingRepository(d.DB)
	statsRepo := repository.NewStatsRepository(d.DB)
	loginRepo := repository.NewLoginRepository(d.DB)
	identityRepo := repository.NewIdentityRepository(d.DB)
	permRepo := repository.NewPermissionRepository(d.DB)

	// 登录守卫 —— 两个【独立】的失败计数器 (⛔ 不得共用一个实例:
	// 共用等价于合成复合键, 而复合键被两个维度的轮换分别绕开)。
	//
	// 后台列「谁被锁着」时用的是同一份 lockPolicy, 两边对「算不算锁着」不会有两种答案。
	lockPolicy := localauth.DefaultPolicy()
	guard, err := localauth.New(
		localauth.TrustCloudflare(), // 实际解析在 gateway 边缘, 这里只是占位契约
		d.Admission,
		repository.NewFailureStore(d.DB, repository.TableFailureIP),
		repository.NewFailureStore(d.DB, repository.TableFailureAccount),
		localauth.WithPolicy(lockPolicy),
		localauth.WithAuditHook(auditToSlog),
	)
	if err != nil {
		return fmt.Errorf("装配登录守卫失败: %w", err)
	}

	// ⭐ 会话守卫 —— 轮换 / 重放检测 / 状态复查 (批次二)。
	//
	// ⚠️ AccountStatusFunc 是【必填】的: 缺它 §7.7"刷新时复查账号状态"
	// 会静默失效, 而失效的表现是"被封禁的用户还能刷新", 没有任何症状。
	// ⭐ 同一个存储也交给 AuthService 做续期预查 (只读), 两边看的是同一张表。
	sessionStore := repository.NewSessionStore(d.DB)
	sessionGuard, err := localauth.NewSessionGuard(
		sessionStore,
		service.NewAccountStatusFunc(userRepo),
		// ⚠️ 这里【显式兜底】—— NewAuthService 内部也有一份默认值,
		// 但它在本函数之后才跑。不兜的话配置缺失时会话守卫直接拒绝构造,
		// 而 AuthService 却会静默用上默认值 —— 两个地方对同一个配置
		// 给出不同答案, 那种不一致比缺省值本身更难查。
		refreshTTLOrDefault(d.AuthSvcCfg.RefreshTokenTTL),
		localauth.WithSessionAudit(auditToSlog),
	)
	if err != nil {
		return fmt.Errorf("装配会话守卫失败: %w", err)
	}

	// ⭐ 口令策略 (§14) —— 泄露检查。
	//
	// ⚠️ fail-open 与"可计数"都在 PasswordPolicy 内部完成, ⛔ 不在调用点:
	// 三处调用各写一套 fail-open 就是同一条规则的三份摹本。
	passwordPolicy := localauth.NewPasswordPolicy(
		localauth.WithBreachChecker(d.BreachChecker),
		localauth.WithPolicyAudit(auditToSlog),
	)

	// ⭐ 改密守卫 (§18 ⑤⑥)。
	passwordGuard, err := localauth.NewPasswordGuard(
		repository.NewCredentialStore(d.DB),
		sessionGuard,
		passwordPolicy,
		localauth.WithPasswordAudit(auditToSlog),
		localauth.WithPasswordRevoker(d.Revocation),
		// ⭐ access token 由 auth 服务签 —— 模块不知道密钥与 claims 形状,
		// ⛔ 也不该知道。这里只把"签一张"的能力交给它。
		localauth.WithAccessTokenIssuer(makeAccessTokenIssuer(
			d.AuthClient, userRepo, accessTTLOrDefault(d.AuthSvcCfg.AccessTokenTTL))),
	)
	if err != nil {
		return fmt.Errorf("装配改密守卫失败: %w", err)
	}
	slog.Info("口令策略已装配", "breach_checker", passwordPolicy.BreachKind())

	// ⭐ 批次四: 验证码守卫 (注册 / 找回 / 改邮箱共用)。
	//
	// 发码限流复用登录守卫的两张计数表, 键带 "send:" 前缀隔开 —— 零 DDL (用户裁决 D4)。
	verifGuard, err := localauth.NewVerificationGuard(
		repository.NewVerificationStore(d.DB),
		mailer.NewVerificationSender(d.Mailer),
		repository.NewFailureStore(d.DB, repository.TableFailureAccount),
		repository.NewFailureStore(d.DB, repository.TableFailureIP),
		d.VerificationPepper,
		localauth.WithVerificationAudit(auditToSlog),
	)
	if err != nil {
		return fmt.Errorf("装配验证码守卫失败: %w", err)
	}
	accounts := repository.NewAccountStore(d.DB)
	registration, err := localauth.NewRegistrationGuard(verifGuard, accounts, d.Admission, passwordPolicy,
		localauth.WithRegistrationAudit(auditToSlog))
	if err != nil {
		return fmt.Errorf("装配注册守卫失败: %w", err)
	}
	recovery, err := localauth.NewRecoveryGuard(verifGuard, accounts, passwordGuard,
		localauth.WithRecoveryAudit(auditToSlog))
	if err != nil {
		return fmt.Errorf("装配找回守卫失败: %w", err)
	}
	emailChange, err := localauth.NewEmailChangeGuard(verifGuard, accounts, sessionGuard,
		localauth.WithEmailChangeRevoker(d.Revocation),
		localauth.WithEmailChangeReissuer(localauth.NewDeviceReissuer(sessionGuard,
			makeAccessTokenIssuer(d.AuthClient, userRepo, accessTTLOrDefault(d.AuthSvcCfg.AccessTokenTTL)))),
		localauth.WithEmailChangeAudit(auditToSlog))
	if err != nil {
		return fmt.Errorf("装配改邮箱守卫失败: %w", err)
	}

	// Service 层
	authSvc, err := service.NewAuthService(
		d.AuthSvcCfg, userRepo, identityRepo, sessionRepo, loginRepo,
		d.AuthClient, registration, permRepo, d.Admission, guard, sessionGuard, sessionStore,
	)
	if err != nil {
		return fmt.Errorf("装配 auth 服务失败: %w", err)
	}
	userSvc := service.NewUserService(
		userRepo, sessionRepo, settingRepo, statsRepo, loginRepo, permRepo, d.PermCache, sessionGuard,
		passwordGuard, d.Revocation, recovery, emailChange,
	)

	accountAdmin, err := service.NewAccountAdminService(service.AccountAdminConfig{
		Repo: repository.NewAccountAdminRepository(d.DB), Users: userRepo, Sessions: sessionGuard,
		Permissions: permRepo, PermCache: d.PermCache, Revocation: d.Revocation, LockPolicy: lockPolicy,
		AccessTTL: accessTTLOrDefault(d.AuthSvcCfg.AccessTokenTTL), LoginsKeptFor: d.LoginsKeptFor,
	})
	if err != nil {
		return fmt.Errorf("装配账号管理失败: %w", err)
	}

	// API handler
	authAPI := api.NewAuthAPI(authSvc)
	userAPI := api.NewUserAPI(userSvc, accountAdmin)

	authPath, authHandler := userv1connect.NewAuthServiceHandler(authAPI)
	userPath, userHandler := userv1connect.NewUserServiceHandler(userAPI)

	mux.Handle(authPath, authHandler)
	mux.Handle(userPath, userHandler)
	return nil
}

// auditToSlog 把守卫的审计事件写进结构化日志。
//
// ⚠️ 这不是可选的装饰。IP 来源不可用时守卫会【降级】(关掉 IP 维度), 而降级
// 唯一的外部症状就是这里的事件 —— 没有它, 一个配错的部署会永久少一个
// 控制面, 且站点看起来完全正常。
//
// # 告警按 event 字段匹配, ⛔ 不要按 msg
//
// msg 是中文、给人读的, 随时可能被改措辞; event 是稳定的机器标识,
// 一旦发布就不改名 (见 localauth.EventKind)。
// 日志经 OTLP → Collector → ClickHouse.otel_logs (带 TraceId, 可跳回调用链),
// 所以一条告警规则形如:
//
//	SELECT count() FROM otel_logs
//	WHERE LogAttributes['event'] = 'login.ip_source_unavailable'
//	  AND Timestamp > now() - INTERVAL 5 MINUTE
//
// ⚠️ 上面这条规则本身【不在本仓】—— 它是 atlhyper 侧的事。
// 本仓的责任到"信号稳定可查"为止。
//
// # 级别按语义分
//
// 降级与存储不可用是 WARN (可自愈或已降级, 但值得关注);
// 单次凭据失败是 DEBUG (业务正常流程; 打成 INFO 的话爆破时日志自己就成了放大器);
// "账号被锁"是 INFO (正常业务事件, 用于审计回溯)。
//
// ⛔ 都不是 ERROR —— ERROR 的数量应该少到每一条都值得看。
func auditToSlog(ctx context.Context, e localauth.AuditEvent) {
	// ⚠️ username 是用户提交的原文, 很多人拿邮箱当用户名 —— 按含 PII 对待。
	// 这里仍然记, 因为审计需要它; 但它不该进任何明文导出。
	attrs := []any{
		"event", string(e.Kind), // ⭐ 告警匹配这个字段
	}
	// ⚠️ 空字段不写 —— 会话类事件没有 username, 登录类事件没有 user_id,
	// 都写成空串只会让查询里到处是 `username=""` 的噪声。
	if e.Username != "" {
		attrs = append(attrs, "username", e.Username)
	}
	if e.UserID != "" {
		attrs = append(attrs, "user_id", e.UserID)
	}
	if e.ClientIP != "" {
		attrs = append(attrs, "client_ip", e.ClientIP)
	}
	// ⭐⭐ Detail 必须记。2026-09-05 之前这里整个丢掉了它 ——
	// 丢的不只是"已吊销 N 条会话"这个数字, 还有【吊销失败】:
	// 重放判定成立却没吊销掉, 意味着攻击者那条链还活着,
	// 而那个失败当时在日志里完全不可见。
	if e.Detail != "" {
		attrs = append(attrs, "detail", e.Detail)
	}

	// ⚠️ 降级判定用 Kind.Degraded() 而不是在这里再列一遍清单 ——
	// 各处各维护一份清单的话, 加新 Kind 时必然漏掉某处,
	// 而漏掉的表现正好是"告警不响"。
	if e.Kind.Degraded() {
		slog.WarnContext(ctx, "登录防护已降级", attrs...)
		return
	}

	switch e.Kind {
	case localauth.EventIPBlocked:
		// ⭐ INFO 而非 DEBUG: 这条是爆破告警的信号源, 生产必须看得见。
		slog.InfoContext(ctx, "登录被 IP 退避拦截", attrs...)
	case localauth.EventLocked:
		slog.InfoContext(ctx, "登录被账号退避拦截", attrs...)
	case localauth.EventDenied:
		// ⭐ INFO: 这条是枚举 / 撞库告警的信号源 (单个 IP 试很多用户名), 按 INFO 门槛也要看得见。
		// 量有上限: 同一个 IP 的失败有效计数到阈值后转为 IP 退避, 之后记的是 ip_blocked、不再记这条
		// (守卫用 gokit localauth 的 DefaultPolicy: 阈值 10、封顶 20、每 5 分钟衰减 1)。
		// ⚠️ 取不到客户端 IP 时 IP 维度不计数, 这道上限不在 (那时另记降级 WARN「登录防护已降级」)。
		slog.InfoContext(ctx, "登录凭据失败", attrs...)
	case localauth.EventAllowed:
		slog.DebugContext(ctx, "登录成功", attrs...)

	// ⭐ 会话事件 (批次二)。
	case localauth.EventSessionReplayDetected:
		// ⚠️ WARN —— 这是【用户为什么突然全部登出】的唯一解释来源。
		// 按本仓的级别语义: 可自愈(重登一次)但值得关注, 聚合超阈值即告警。
		slog.WarnContext(ctx, "检测到 refresh token 重放, 已吊销该用户全部会话", attrs...)
	case localauth.EventSessionRefreshRejected:
		// ⭐ DEBUG —— 正常登出/会话过期后的一次后台刷新在生产中【大量发生】, 且没有退避之类的上限,
		// 打成 INFO 的话它自己就成了日志放大器, 并且会把 replay_detected 淹掉。
		slog.DebugContext(ctx, "刷新被拒 (非重放)", attrs...)
	case localauth.EventSessionAccountInactive:
		slog.InfoContext(ctx, "刷新时发现账号状态不允许登录, 会话已吊销", attrs...)
	case localauth.EventSessionPasswordChanged:
		slog.InfoContext(ctx, "会话建立于改密之前, 已吊销", attrs...)

	// ⭐ 口令策略 (批次三 §14)。
	case localauth.EventPasswordBreached:
		// ⚠️ INFO —— 用户选了个烂口令是正常业务流程, 且 geass 采用警告放行,
		// 它甚至不中断流程。⛔ 记成 WARN 会在正常使用中持续刷屏。
		slog.InfoContext(ctx, "新口令出现在已知泄露集合中, 已警告并放行", attrs...)
	case localauth.EventBreachCheckUnavailable:
		// ⚠️⚠️ WARN —— 这条是【fail-open 的代价凭证】。
		//
		// ⛔ 没有它, 泄露库可以挂三个月而没人知道: fail-open 的表现
		// 与"一切正常"完全一样(照常改密、无报错、无拒绝)。
		// §14.2.3 要求它可计数, 而全仓没有 metrics 设施, 所以
		// "可计数"就落在这条日志的 event 字段上 —— 按分钟聚合即出曲线。
		slog.WarnContext(ctx, "泄露口令检查不可用, 已放行 (fail-open)", attrs...)

	case localauth.EventPasswordChanged:
		slog.InfoContext(ctx, "口令已更新, 旧会话已吊销", attrs...)
	case localauth.EventPasswordInitialized:
		// ⚠️ 与 changed 分开 —— 这是【认证面的实质变化】:
		// 一个原本只能 SSO 登录的账号从此多了一条口令入口。
		slog.InfoContext(ctx, "账号首次设置口令, 新增口令登录入口", attrs...)
	case localauth.EventPasswordRevokeFailed:
		// ⚠️⚠️ ERROR —— 少数真正需要人介入的情形: 口令变了而旧会话还活着。
		// §7.7 应当在下一次 refresh 时兜住, 但"应当"不等于"确认",
		// 而攻击者的会话可能就在其中。
		slog.ErrorContext(ctx, "口令已更新但吊销旧会话失败, 旧会话仍然有效", attrs...)
	case localauth.EventPasswordReissueFailed:
		// ⚠️ WARN 而非 ERROR: 用户重新登录即可, 无安全后果。
		slog.WarnContext(ctx, "改密后为当前设备重签会话失败, 用户需重新登录", attrs...)

	// ⭐ 吊销纪元 (批次三 D1)。
	case localauth.EventRevocationCheckUnavailable:
		// ⚠️ WARN —— fail-open 的代价凭证。⛔ 没有它, Redis 挂掉后
		// "封禁立即生效"会静默退化成"最长 900 秒后生效", 而表现与
		// 一切正常完全一样。
		slog.WarnContext(ctx, "吊销纪元查询不可用, 已放行 (fail-open)", attrs...)
	case localauth.EventRevocationWriteFailed:
		// ⚠️ WARN 而非 ERROR: 只丢"立刻生效"这一层, §7.7 仍保证最终生效。
		slog.WarnContext(ctx, "吊销纪元写入失败, 本次吊销将延迟到 token 过期后生效", attrs...)

	// ⭐ 验证码流程 (批次四)。
	case localauth.EventVerificationThrottled:
		slog.InfoContext(ctx, "发码被限流", attrs...)
	case localauth.EventVerificationThrottleUnavailable:
		slog.WarnContext(ctx, "发码限流的计数存储不可用, 已放行 (fail-open)", attrs...)
	case localauth.EventVerificationIPUnavailable:
		slog.WarnContext(ctx, "发码时来源 IP 不可信, 只做了地址维度限流", attrs...)
	case localauth.EventVerificationSendFailed:
		// ⚠️⚠️ WARN —— 投递是异步的, 用户看不到失败 (刻意: 告诉他就等于告诉他邮箱存在)。
		// ⛔ 这是注册/找回唯一的失败可见性; 没有它, 发信可以坏三个月没人知道。
		slog.WarnContext(ctx, "验证消息投递失败", attrs...)
	case localauth.EventVerificationCodeMismatch:
		slog.DebugContext(ctx, "验证码不匹配", attrs...)
	case localauth.EventVerificationExhausted:
		slog.InfoContext(ctx, "验证码尝试次数用尽, 已作废 (在线猜码的信号)", attrs...)
	case localauth.EventVerificationConsumeFailed:
		slog.WarnContext(ctx, "业务已写入但验证码未消费", attrs...)
	case localauth.EventAccountRegistered:
		slog.InfoContext(ctx, "新账号已注册", attrs...)
	case localauth.EventRecoveryAddressChanged:
		// ⚠️ WARN —— 找回完成时码发往的地址已不是当前已验证地址: 正是接管链的形状。
		slog.WarnContext(ctx, "找回完成时恢复地址已变更, 已拒绝", attrs...)
	case localauth.EventPasswordReset:
		slog.InfoContext(ctx, "凭验证码重置了口令, 旧会话已吊销", attrs...)
	case localauth.EventEmailChanged:
		slog.InfoContext(ctx, "邮箱已更改, 旧会话已吊销", attrs...)
	case localauth.EventEmailNotifyFailed:
		// ⚠️ WARN —— 通知旧地址是受害者唯一能知道"恢复地址被改了"的渠道。
		slog.WarnContext(ctx, "改邮箱后通知旧地址失败", attrs...)

	default:
		// ⛔⛔ 这个 default 是【必须的】, 不是防御性冗余。
		//
		// ⚠️ 上面这份清单是 EventKind 的第二份副本, 而副本一定会漏 ——
		// 2026-09-05 就漏过一次: 批次二加了四个 session 事件, 这里一个
		// case 都没加, 也没有 default, 于是它们【一条都不记】。
		// 包括 replay_detected —— 那条注释白纸黑字写着"缺了它, 用户会遇到
		// 一次无法解释的全体登出", 而它当时正好就是缺的。
		//
		// ⭐ 有了 default, 漏加 case 的后果退化成"级别可能不合适",
		// 而不是"这个事件在生产中不存在"。安静地什么都不做是最坏的那种失败:
		// 它没有症状, 只有在需要查的那天才发现什么都没有。
		slog.InfoContext(ctx, "未分级的审计事件 (auditToSlog 漏了 case)", attrs...)
	}
}

// refreshTTLOrDefault 与 service.NewAuthService 内的默认值保持一致。
//
// ⚠️ 两处写同一个默认值是重复, 但把它抽成常量要跨包导出一个只用两次的东西。
// ⭐ 折中: 保留重复但在两边都注明"改一处必须改另一处"。
// (30 天, 与 service.NewAuthService 一致)
func refreshTTLOrDefault(d time.Duration) time.Duration {
	if d <= 0 {
		return 30 * 24 * time.Hour
	}
	return d
}

// makeAccessTokenIssuer 把"签一张 access token"这件事包成模块要的回调。
//
// # ⚠️ claims 必须与登录/刷新路径【完全一致】
//
// 三条路径(登录 / 刷新 / 改密重签)签出来的 token 会被同一个 gateway 中间件
// 消费。少一个 claim 就是一个只在某条路径上出现的怪 bug ——
// 比如漏了 sid, 用户改密之后"登出其它设备"就会拒绝执行,
// ⛔ 而且只在"改完密码没重新登录过"这个窗口里复现。
//
// ⚠️ 所以这里【刻意重复】了 auth_service 里那份 claims 的形状。
// 真正的收敛要等注册编排一起搬进模块(批次四), 在那之前
// 改任何一处 claims 都必须同时改这里。
func makeAccessTokenIssuer(
	authClient client.AuthClient, userRepo repository.UserRepository, ttl time.Duration,
) localauth.AccessTokenIssuer {
	return func(ctx context.Context, userID, sessionID string) (string, time.Time, error) {
		uid, err := binuuid.Parse(userID)
		if err != nil {
			return "", time.Time{}, fmt.Errorf("user_id 不是合法 UUID: %w", err)
		}
		u, err := userRepo.GetByID(ctx, uid)
		if errors.Is(err, repository.ErrUserNotFound) {
			return "", time.Time{}, fmt.Errorf("用户 %s 不存在", userID) // 刚建好 / 刚校验过的用户, 没有 = 数据坏了
		}
		if err != nil {
			return "", time.Time{}, fmt.Errorf("读取用户失败: %w", err)
		}
		res, err := authClient.Sign(ctx, map[string]any{
			"userId":   u.ID.String(),
			"username": u.Username,
			"sid":      sessionID,
		}, ttl)
		if err != nil {
			return "", time.Time{}, fmt.Errorf("签发 access_token 失败: %w", err)
		}
		return res.Token, res.ExpiresAt, nil
	}
}

// accessTTLOrDefault ⚠️ 与 AuthService 内部的默认值必须一致 ——
// 两处给同一个配置不同的默认值, 会让"改密重签出来的 token"
// 与"登录签出来的"有效期不同, 而那种不一致极难察觉。
func accessTTLOrDefault(d time.Duration) time.Duration {
	if d <= 0 {
		return time.Hour
	}
	return d
}
