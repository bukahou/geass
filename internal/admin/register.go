package admin

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/admin/v1/adminv1connect"
	"github.com/bukahou/geass-v3/pkg/cache"
)

// Register 装配 admin 三层 (repo → service → API handler) 并注册到 mux。
//
// c/cacheReady 由 cmd/admin/main.go 装配注入 (Redis 不可达时降级为 noop + false)。
func Register(mux *http.ServeMux, db *gorm.DB, c cache.Cache, cacheReady bool) {
	repo := NewRepository(db)
	svc := NewService(repo, c, cacheReady)
	api := NewAPI(svc)

	path, handler := adminv1connect.NewAdminServiceHandler(api)
	mux.Handle(path, handler)
}
