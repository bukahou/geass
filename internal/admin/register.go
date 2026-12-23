package admin

import (
	"net/http"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/admin/v1/adminv1connect"
	"github.com/bukahou/geass/pkg/cache"
)

// Register 装配 admin 三层 (repo → service → API handler) 并注册到 mux。
//
// c/cacheEnabled 由 cmd/admin/main.go 经 cache.OpenOptional 装配注入 (没配 Redis 时为 noop + false)。
// cacheTTL 是 media 服务的查询缓存存多久: 改完资料没清掉缓存时, 据此说明主站多久以后才更新。
// mediaCDNBaseURL 用来拼封面的完整地址。
func Register(mux *http.ServeMux, db *gorm.DB, c cache.Cache, cacheEnabled bool, cacheTTL time.Duration, mediaCDNBaseURL string) {
	repo := NewRepository(db)
	works := NewWorkService(repo, mediaCDNBaseURL)
	quality := NewQualityService(repo, works)
	svc := NewService(repo, c, cacheEnabled, cacheTTL)
	api := NewAPI(svc, NewReportService(repo, quality, mediaCDNBaseURL), works, quality, NewWorkEditService(repo, works, svc))

	path, handler := adminv1connect.NewAdminServiceHandler(api)
	mux.Handle(path, handler)
}
