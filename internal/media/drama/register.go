package drama

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/media/drama/v1/dramav1connect"
	"github.com/bukahou/geass-v3/internal/media/shared"
	"github.com/bukahou/geass-v3/pkg/cache"
)

// Register 装配 drama 三层 (repo → service → API handler) 并注册到 mux。
//
// 入参为散参数 (跟 anime.Register 一致), 由 internal/media/server.go 协调器调用。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder, c cache.Cache, ttl shared.CacheTTL) {
	repo := NewRepository(db)
	// 装饰器: 只给筛选器选项一档加缓存, 其余方法原样透传。
	// 传 noop 实现即等价于不加缓存, 本地与生产因此走同一条代码路径。
	repo = NewCachedRepository(repo, c, ttl)
	svc := NewService(repo, urlBuilder)
	api := NewAPI(svc)

	path, handler := dramav1connect.NewDramaServiceHandler(api)
	mux.Handle(path, handler)
}
