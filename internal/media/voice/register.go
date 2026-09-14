package voice

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	"github.com/bukahou/geass/internal/media/shared"
)

// Register 装配 voice 三层并注册到 mux。
//
// ⚠️ 不接缓存装饰器: 其余资源缓存的是筛选下拉的 ListUsed* 选项, voice 没有这一档;
// 在用标签计数与其余资源一样不缓存 (关联表几十行, 覆盖索引扫描)。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder) {
	svc := NewService(NewRepository(db), urlBuilder)
	path, handler := voicev1connect.NewVoiceServiceHandler(NewAPI(svc))
	mux.Handle(path, handler)
}
