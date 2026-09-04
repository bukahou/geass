// Package user 是 user 服务的顶层装配 (注册 2 个 service handler)。
package user

import (
	"fmt"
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

	// Service 层
	authSvc, err := service.NewAuthService(
		d.AuthSvcCfg, userRepo, identityRepo, sessionRepo, loginRepo,
		d.AuthClient, d.VerifStore, d.Mailer, d.Admission,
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
