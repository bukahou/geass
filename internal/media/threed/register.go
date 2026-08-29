package threed

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/media/threed/v1/threedv1connect"
	"github.com/bukahou/geass-v3/internal/media/shared"
	"github.com/bukahou/geass-v3/pkg/cache"
)

// Register 装配 threed 三层并注册到 mux。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder, c cache.Cache, ttl shared.CacheTTL) {
	repo := NewRepository(db)
	// 装饰器: 只给筛选器选项一档加缓存, 其余方法原样透传。
	// 传 noop 实现即等价于不加缓存, 本地与生产因此走同一条代码路径。
	repo = NewCachedRepository(repo, c, ttl)
	svc := NewService(repo, urlBuilder)
	api := NewAPI(svc)

	path, handler := threedv1connect.NewThreedServiceHandler(api)
	mux.Handle(path, handler)
}
