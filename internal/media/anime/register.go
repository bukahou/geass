package anime

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/media/anime/v1/animev1connect"
	"github.com/bukahou/geass-v3/internal/media/shared"
	"github.com/bukahou/geass-v3/pkg/cache"
)

// Register 装配 anime 三层 (repo → service → API handler) 并注册到 mux。
//
// 入参为散参数 (而非 Deps struct), 因为当前 anime 装配只需 2 个外部依赖,
// 直接散开比 struct 简洁。未来共享依赖 ≥4 个时再引入 Deps struct (YAGNI)。
//
// 注: 即使加新资源依赖 (如 cache), 也优先在本函数加参数而不是定义 struct,
// 直到参数确实增到难读时再统一升级。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder, c cache.Cache, ttl shared.CacheTTL) {
	repo := NewRepository(db)
	// 装饰器: 只给筛选器选项一档加缓存, 其余方法原样透传。
	// 传 noop 实现即等价于不加缓存, 本地与生产因此走同一条代码路径。
	repo = NewCachedRepository(repo, c, ttl)
	svc := NewService(repo, urlBuilder)
	api := NewAPI(svc)

	path, handler := animev1connect.NewAnimeServiceHandler(api)
	mux.Handle(path, handler)
}
