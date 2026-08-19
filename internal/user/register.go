// Package user 是 user 服务的顶层装配 (注册 2 个 service handler)。
package user

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/user/v1/userv1connect"
	"github.com/bukahou/geass-v3/internal/user/api"
	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/service"
	"github.com/bukahou/geass-v3/internal/user/verification"
)

// Deps 是 Register 的依赖集合 (依赖较多, 用 struct 封装清晰)。
type Deps struct {
	DB         *gorm.DB
	AuthClient client.AuthClient
	VerifStore verification.Store
	Mailer     mailer.Mailer
	AuthSvcCfg service.AuthServiceConfig
	UserSvcCfg service.UserServiceConfig
}

// Register 装配 user 服务 (2 个 Connect handler) 并注册到 mux。
func Register(mux *http.ServeMux, d Deps) {
	// Repository 层
	userRepo := repository.NewUserRepository(d.DB)
	sessionRepo := repository.NewSessionRepository(d.DB)
	settingRepo := repository.NewSettingRepository(d.DB)
	statsRepo := repository.NewStatsRepository(d.DB)
	loginRepo := repository.NewLoginRepository(d.DB)
	identityRepo := repository.NewIdentityRepository(d.DB)

	// Service 层
	authSvc := service.NewAuthService(d.AuthSvcCfg, userRepo, identityRepo, sessionRepo, loginRepo, d.AuthClient, d.VerifStore, d.Mailer)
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
}
