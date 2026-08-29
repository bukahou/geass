package tag

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/media/shared"
	"github.com/bukahou/geass-v3/pkg/cache"

	"github.com/bukahou/geass-v3/gen/media/tag/v1/tagv1connect"
)

// Register 装配 tag 三层 (repo → service → API handler) 并注册到 mux。
//
// 注: 跟其他 5 资源的 Register 签名不同, tag 不依赖 urlBuilder
// (ISP 原则 — tag 没有 URL 拼接需求, 不假装依赖统一)。
func Register(mux *http.ServeMux, db *gorm.DB, c cache.Cache, ttl shared.CacheTTL) {
	repo := NewRepository(db)
	// 装饰器: 只给筛选器选项一档加缓存, 其余方法原样透传。
	// 传 noop 实现即等价于不加缓存, 本地与生产因此走同一条代码路径。
	repo = NewCachedRepository(repo, c, ttl)
	svc := NewService(repo)
	api := NewAPI(svc)

	path, handler := tagv1connect.NewTagServiceHandler(api)
	mux.Handle(path, handler)
}
