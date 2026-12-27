// Package user 是 user 服务的顶层装配 (注册 2 个 service handler)。
package user

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/user/api"
	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/identitykernel"
	"github.com/bukahou/geass/internal/user/letters"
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

	// Messages 投递信的; 文字与版式由这里套上 (见 mailer.LetterSender), 成没成也在这里记 (mailer.RecordingSender)。NoopMailer = 这个环境不发信
	Messages localaccount.MessageSender
	// MailContact 信里写的联系邮箱; MailHeaderImage 信头背景图的 https 地址。都可空
	MailContact     string
	MailHeaderImage string
	// MailHourlyLimit 每小时全站最多寄几封验证码的信, 必须大于 0
	MailHourlyLimit int

	// VerificationPepper 验证码的 HMAC 密钥, 至少 16 字节。⛔ 凭证, 不给默认值。
	VerificationPepper []byte

	// AccessTokenTTL 访问令牌的有效期, 必须大于 0。
	AccessTokenTTL time.Duration

	// RefreshTokenTTL 会话 (refresh token) 的有效期, 必须大于 0 (会话守卫构造时核对)。
	RefreshTokenTTL time.Duration

	// RefreshReuseGrace 刚被换下的 refresh 再来时不判重放的时长 (见 repository.WithReuseGrace); 0 = 不宽限。
	RefreshReuseGrace time.Duration

	// LoginsKeptFor 登录记录保留多久 (定期清理用的同一个值), 后台登录记录页据此说明能看多久以前的。
	LoginsKeptFor time.Duration

	// PermCache 是权限缓存。⛔ 只有 Redis 一层, 不得在进程内再加 LRU ——
	// 见 service/permission_cache.go 的注释。nil 表示不缓存 (每次查库)。
	PermCache cache.Cache

	// Admission 决定【谁能建号】, 自助注册与第三方首次登录 (新旧两条) 共用同一份。
	// ⛔ 无默认值: 缺它 Register 会报错而不是猜一个。
	Admission identitykernel.Admission

	// SocialLogin 经身份内核的第三方登录; nil = 没配上游, 登录入口按「暂时不可用」送回 FrontendBaseURL。
	SocialLogin *identitykernel.SocialConfig
	// FrontendBaseURL 网站的地址; 信里的按钮与找回的链接也指向它 (空 = 信里只有码与文字)
	FrontendBaseURL string
	// AuthRootSecret 登录相关密钥的根; 空 = 不给登录过的设备发凭据
	AuthRootSecret string

	// Epochs 吊销纪元: 改密、封禁之后, 已经签发的访问令牌立刻失效。
	//
	// ⚠️ nil = 不启用 —— 那时只对续期立即生效, 已签发的访问令牌要等到期。
	// ⛔ 它与 gateway 那侧【必须用同一个 Redis 与同一个键前缀】(见 pkg/revocationstore),
	// 否则一边写一边读不到, 症状是"吊销永远不生效"而两边各自看都健康。
	Epochs localaccount.EpochStore

	// BreachChecker 泄露口令检查; nil = 不检查 (启动日志写明), 命中时警告放行。
	BreachChecker localaccount.BreachChecker
}

// Background 要在后台跑、关停时要收尾的事。
type Background struct {
	social  *identitykernel.SocialLogin // nil = 没配上游
	local   *identitykernel.LocalAccounts
	records *service.LoginRecorder
}

// Start 起后台任务 (取上游的发现文档、定时清内核的过期数据), 在开始接请求之前调一次; ctx 取消时任务退出。
func (b *Background) Start(ctx context.Context) {
	if b.social != nil {
		b.social.Start(ctx)
	}
	go func() { _ = b.local.RunMaintenance(ctx) }() // 失败它自己写日志, 只在 ctx 取消时返回
}

// Drain 等请求之外还没做完的事: 在途的信 (不等就丢了, 内核不重发) 与登录记录。停止接请求之后调, ctx 给期限。
func (b *Background) Drain(ctx context.Context) {
	if err := b.local.WaitDeliveries(ctx); err != nil {
		slog.WarnContext(ctx, "关停时还有信没发完", "err", err)
	}
	b.records.Wait(ctx)
}

// Register 装配 user 服务并注册到 mux: 2 个 Connect handler, 与第三方登录的三个浏览器地址。
func Register(ctx context.Context, mux *http.ServeMux, d Deps) (*Background, error) {
	pool, err := d.DB.DB()
	if err != nil {
		return nil, fmt.Errorf("取数据库连接池失败: %w", err)
	}
	if err := identitykernel.CheckLocalSchema(ctx, pool); err != nil {
		return nil, err
	}

	// Repository 层
	userRepo := repository.NewUserRepository(d.DB)
	sessionRepo := repository.NewSessionRepository(d.DB)
	permRepo := repository.NewPermissionRepository(d.DB)
	// ⭐ 会话守卫与续期预查用的是同一个存储 (预查只读), 两边看的是同一张表。
	sessionStore := repository.NewSessionStore(d.DB, repository.WithReuseGrace(d.RefreshReuseGrace))

	// 会话: 轮换 / 重放检测 / 状态复查 (gokit), 签令牌, 登录记录
	sessionGuard, err := localauth.NewSessionGuard(sessionStore, service.NewAccountStatusFunc(userRepo), d.RefreshTokenTTL,
		localauth.WithSessionAudit(logSessionEvent))
	if err != nil {
		return nil, fmt.Errorf("装配会话守卫失败: %w", err)
	}
	tokens, err := service.NewAccessTokens(d.AuthClient, d.Epochs, d.AccessTokenTTL)
	if err != nil {
		return nil, err
	}
	devices, err := service.NewDeviceSessions(sessionGuard, userRepo, tokens)
	if err != nil {
		return nil, err
	}
	records := service.NewLoginRecorder(repository.NewLoginRepository(d.DB), userRepo)

	// 每寄一封信记一行成没成。这个环境不发信时不记: 那不是寄出
	deliveries := repository.NewMailDeliveryRepository(d.DB)
	_, silent := d.Messages.(*mailer.NoopMailer)
	outgoing := d.Messages
	if !silent {
		outgoing = mailer.NewRecordingSender(d.Messages, deliveries)
	}

	// 本地账号的规则 (身份内核)
	local, err := identitykernel.NewLocalAccounts(identitykernel.LocalConfig{
		Store: repository.NewLocalAccountStore(d.DB), DB: pool, Revoker: repository.NewSessionRevoker(d.DB), Epochs: d.Epochs,
		Messages: mailer.NewLetterSender(outgoing, letters.NewComposer(letters.Options{
			SiteURL: d.FrontendBaseURL, Contact: d.MailContact, HeaderImage: d.MailHeaderImage,
		})),
		MailContact: d.MailContact, MailHourlyLimit: d.MailHourlyLimit, Admission: d.Admission,
		CodeKey: d.VerificationPepper, RootSecret: d.AuthRootSecret, FrontendBaseURL: d.FrontendBaseURL,
		Breach: d.BreachChecker, Events: identitykernel.ObserveLocalAccounts(records),
	})
	if err != nil {
		return nil, err
	}
	signIns, err := service.NewSignIns(devices, userRepo, permRepo, records)
	if err != nil {
		return nil, err
	}
	recent, err := service.NewRecentAuth(sessionRepo, local.Policy())
	if err != nil {
		return nil, err
	}
	identities := repository.NewIdentityRepository(d.DB)

	// Service 层
	authSvc, err := service.NewAuthService(service.AuthServiceConfig{
		Local: local.Accounts, Users: userRepo, SignIns: signIns, Devices: devices, Tokens: tokens,
		Sessions: sessionGuard, SessionLookup: sessionStore, SessionRepo: sessionRepo,
		Identities: identities, Admission: d.Admission.Policy(),
	})
	if err != nil {
		return nil, fmt.Errorf("装配 auth 服务失败: %w", err)
	}
	userSvc, err := service.NewUserService(service.UserServiceConfig{
		Users: userRepo, Permissions: permRepo, PermCache: d.PermCache, Sessions: sessionGuard, Recent: recent,
		SignIns: signIns, Local: local.Accounts, Identities: identities,
	})
	if err != nil {
		return nil, err
	}
	accountAdmin, err := service.NewAccountAdminService(service.AccountAdminConfig{
		Repo: repository.NewAccountAdminRepository(d.DB), Users: userRepo, Sessions: sessionGuard,
		Permissions: permRepo, PermCache: d.PermCache, AccessTTL: d.AccessTokenTTL, LoginsKeptFor: d.LoginsKeptFor,
		Kernel: local.Admin, Recent: recent, Counters: local.Counters, LockRules: local.ThrottleRules(), RevokesAccess: d.Epochs != nil,
	})
	if err != nil {
		return nil, fmt.Errorf("装配账号管理失败: %w", err)
	}

	mail, err := service.NewMailReporter(deliveries, permRepo, d.PermCache, !silent)
	if err != nil {
		return nil, err
	}

	// API handler
	mux.Handle(userv1connect.NewAuthServiceHandler(api.NewAuthAPI(authSvc)))
	mux.Handle(userv1connect.NewUserServiceHandler(api.NewUserAPI(userSvc, accountAdmin, mail)))

	background := &Background{local: local, records: records}
	if d.SocialLogin == nil {
		identitykernel.RegisterDisabled(mux, d.FrontendBaseURL)
		return background, nil
	}
	if background.social, err = identitykernel.NewSocialLogin(*d.SocialLogin, repository.NewSocialAccountStore(d.DB), authSvc); err != nil {
		return nil, err
	}
	background.social.Register(mux)
	return background, nil
}

// logSessionEvent 把会话守卫 (gokit) 的事件写进日志。口令、注册、找回的事件由身份内核发, 见 identitykernel 的 events.go。
//
// 告警按 event 字段匹配, ⛔ 不要按 msg: msg 是给人读的, 随时可能改措辞; event 是稳定的机器标识。
// ⛔ 不记 Attempted: 那是提交上来的原文。
func logSessionEvent(ctx context.Context, e localauth.AuditEvent) {
	attrs := []any{"event", string(e.Kind)}
	if e.UserID != "" {
		attrs = append(attrs, "user_id", e.UserID)
	}
	if e.Detail != "" {
		attrs = append(attrs, "detail", e.Detail)
	}
	switch e.Kind {
	case localauth.EventSessionReplayDetected:
		// ⚠️ WARN: 这是【用户为什么突然全部登出】的唯一解释来源。
		slog.WarnContext(ctx, "检测到 refresh token 重放, 已吊销该用户全部会话", attrs...)
	case localauth.EventSessionRefreshRejected:
		// ⭐ DEBUG: 正常登出、会话过期后的一次后台续期大量发生, 打成 INFO 会把 replay_detected 淹掉。
		slog.DebugContext(ctx, "刷新被拒 (非重放)", attrs...)
	case localauth.EventSessionAccountInactive:
		slog.InfoContext(ctx, "刷新时发现账号状态不允许登录, 会话已吊销", attrs...)
	case localauth.EventSessionPasswordChanged:
		slog.InfoContext(ctx, "会话建立于改密之前, 已吊销", attrs...)
	default:
		// ⛔ 必须有: 漏加一种时退化成「级别可能不合适」, 而不是「这个事件在生产中不存在」。
		slog.InfoContext(ctx, "会话事件", attrs...)
	}
}
