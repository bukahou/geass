package admin

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/admin/v1/adminv1connect"
	"github.com/bukahou/geass/pkg/cache"
)

// Register 装配 admin 三层 (repo → service → API handler) 并注册到 mux。
//
// c/cacheEnabled 由 cmd/admin/main.go 经 cache.OpenOptional 装配注入 (没配 Redis 时为 noop + false)。
// mediaCDNBaseURL 用来拼封面的完整地址。
func Register(mux *http.ServeMux, db *gorm.DB, c cache.Cache, cacheEnabled bool, mediaCDNBaseURL string) {
	repo := NewRepository(db)
	works := NewWorkService(repo, mediaCDNBaseURL)
	quality := NewQualityService(repo, works)
	api := NewAPI(NewService(repo, c, cacheEnabled), NewReportService(repo, quality, mediaCDNBaseURL), works, quality)

	path, handler := adminv1connect.NewAdminServiceHandler(api)
	mux.Handle(path, handler)
}
