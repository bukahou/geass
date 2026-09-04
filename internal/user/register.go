// Package user 是 user 服务的顶层装配 (注册 2 个 service handler)。
package user

import (
	"fmt"
	"log/slog"
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/user/v1/userv1connect"
	"github.com/bukahou/geass-v3/internal/user/api"
	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/service"
	"github.com/bukahou/geass-v3/internal/user/verification"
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

	// Service 层
	authSvc, err := service.NewAuthService(
		d.AuthSvcCfg, userRepo, identityRepo, sessionRepo, loginRepo,
		d.AuthClient, d.VerifStore, d.Mailer, d.Admission, guard,
	)
	if err != nil {
		return fmt.Errorf("装配 auth 服务失败: %w", err)
	}
	userSvc := service.NewUserService(
		d.UserSvcCfg,
		userRepo, sessionRepo, settingRepo, statsRepo, loginRepo,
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
// 唯一的外部症状就是这里的 ip_source_unavailable —— 没有它, 一个配错的
// 部署会永久少一个控制面, 且站点看起来完全正常。
//
// ⚠️ 级别按语义分: 降级与存储不可用是 WARN (可自愈或已降级, 但值得关注);
// 单次凭据失败是 DEBUG (业务正常流程, 生产默认关闭, 否则爆破时日志自己会成为放大器);
// "账号被锁"是 INFO (正常业务事件, 用于审计回溯)。
//
// ⛔ 都不是 ERROR —— ERROR 的数量应该少到每一条都值得看。
func auditToSlog(e localauth.AuditEvent) {
	// ⚠️ username 是用户提交的原文, 很多人拿邮箱当用户名 —— 按含 PII 对待。
	// 这里仍然记, 因为审计需要它; 但它不该进任何明文导出。
	attrs := []any{"username", e.Username, "client_ip", e.ClientIP}

	switch e.Kind {
	case "ip_source_unavailable":
		slog.Warn("客户端来源 IP 不可用, 登录防护的 IP 维度已降级", attrs...)
	case "ip_store_unavailable", "acct_store_unavailable":
		slog.Warn("失败计数存储不可用, 该维度本次未生效", append(attrs, "kind", e.Kind)...)
	case "locked":
		slog.Info("登录被退避拦截", attrs...)
	case "denied":
		slog.Debug("登录凭据失败", attrs...)
	case "allowed":
		slog.Debug("登录成功", attrs...)
	}
}
