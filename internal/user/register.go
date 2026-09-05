// Package user 是 user 服务的顶层装配 (注册 2 个 service handler)。
package user

import (
	"context"
	"fmt"
	"github.com/bukahou/geass-v3/pkg/binuuid"
	"log/slog"
	"net/http"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/user/v1/userv1connect"
	"github.com/bukahou/geass-v3/internal/user/api"
	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/service"
	"github.com/bukahou/geass-v3/internal/user/verification"
	"github.com/bukahou/geass-v3/pkg/cache"
	"github.com/bukahou/geass-v3/pkg/localauth"
)

// Deps 是 Register 的依赖集合 (依赖较多, 用 struct 封装清晰)。
type Deps struct {
	DB         *gorm.DB
	AuthClient client.AuthClient
	VerifStore verification.Store
	Mailer     mailer.Mailer
	AuthSvcCfg service.AuthServiceConfig
	UserSvcCfg service.UserServiceConfig

	// PermCache 是权限缓存。⛔ 只有 Redis 一层, 不得在进程内再加 LRU ——
	// 见 service/permission_cache.go 的注释。nil 表示不缓存 (每次查库)。
	PermCache cache.Cache

	// Admission 决定【谁能建号】, 自助注册与联邦 JIT 建号共用同一份。
	// ⛔ 无默认值: 缺它 Register 会报错而不是猜一个 —— 见 NewAuthService。
	Admission localauth.Admission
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
	guard, err := localauth.New(
		localauth.TrustCloudflare(), // 实际解析在 gateway 边缘, 这里只是占位契约
		d.Admission,
		repository.NewFailureStore(d.DB, repository.TableFailureIP),
		repository.NewFailureStore(d.DB, repository.TableFailureAccount),
		localauth.WithAuditHook(auditToSlog),
	)
	if err != nil {
		return fmt.Errorf("装配登录守卫失败: %w", err)
	}

	// ⭐ 会话守卫 —— 轮换 / 重放检测 / 状态复查 (批次二)。
	//
	// ⚠️ AccountStatusFunc 是【必填】的: 缺它 §7.7"刷新时复查账号状态"
	// 会静默失效, 而失效的表现是"被封禁的用户还能刷新", 没有任何症状。
	sessionGuard, err := localauth.NewSessionGuard(
		repository.NewSessionStore(d.DB),
		func(ctx context.Context, userID string) (localauth.AccountStatus, error) {
			uid, perr := binuuid.Parse(userID)
			if perr != nil {
				return localauth.AccountStatus{}, perr
			}
			u, uerr := userRepo.GetByID(ctx, uid)
			if uerr != nil {
				return localauth.AccountStatus{}, uerr
			}
			if u == nil {
				// ⚠️ 用户没了 → 会话当然失效。⛔ 这【不是】错误 ——
				// 报错会让它走上"存储故障"那条分支, 而两者处置相反。
				return localauth.AccountStatus{Active: false}, nil
			}
			var changedAt time.Time
			if u.PasswordChangedAt != nil {
				changedAt = *u.PasswordChangedAt
			}
			return localauth.AccountStatus{
				Active:            u.Status.CanLogin(),
				PasswordChangedAt: changedAt,
			}, nil
		},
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

	// Service 层
	authSvc, err := service.NewAuthService(
		d.AuthSvcCfg, userRepo, identityRepo, sessionRepo, loginRepo,
		d.AuthClient, d.VerifStore, d.Mailer, permRepo, d.Admission, guard, sessionGuard,
	)
	if err != nil {
		return fmt.Errorf("装配 auth 服务失败: %w", err)
	}
	userSvc := service.NewUserService(
		d.UserSvcCfg,
		userRepo, sessionRepo, settingRepo, statsRepo, loginRepo, permRepo, d.PermCache, sessionGuard,
		d.VerifStore, d.Mailer,
	)

	// API handler
	authAPI := api.NewAuthAPI(authSvc)
	userAPI := api.NewUserAPI(userSvc)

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
		// (对比 EventDenied 走 DEBUG —— 单次密码错是业务正常流程,
		//  打成 INFO 的话爆破时日志自己就成了放大器。)
		slog.InfoContext(ctx, "登录被 IP 退避拦截", attrs...)
	case localauth.EventLocked:
		slog.InfoContext(ctx, "登录被账号退避拦截", attrs...)
	case localauth.EventDenied:
		slog.DebugContext(ctx, "登录凭据失败", attrs...)
	case localauth.EventAllowed:
		slog.DebugContext(ctx, "登录成功", attrs...)

	// ⭐ 会话事件 (批次二)。
	case localauth.EventSessionReplayDetected:
		// ⚠️ WARN —— 这是【用户为什么突然全部登出】的唯一解释来源。
		// 按本仓的级别语义: 可自愈(重登一次)但值得关注, 聚合超阈值即告警。
		slog.WarnContext(ctx, "检测到 refresh token 重放, 已吊销该用户全部会话", attrs...)
	case localauth.EventSessionRefreshRejected:
		// ⭐ DEBUG —— 与 EventDenied 同理: 正常登出/会话过期后的一次后台刷新
		// 在生产中【大量发生】, 打成 INFO 的话它自己就成了日志放大器,
		// 并且会把 replay_detected 淹掉。
		slog.DebugContext(ctx, "刷新被拒 (非重放)", attrs...)
	case localauth.EventSessionAccountInactive:
		slog.InfoContext(ctx, "刷新时发现账号状态不允许登录, 会话已吊销", attrs...)
	case localauth.EventSessionPasswordChanged:
		slog.InfoContext(ctx, "会话建立于改密之前, 已吊销", attrs...)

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
