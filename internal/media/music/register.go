package music

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/media/music/v1/musicv1connect"
	"github.com/bukahou/geass/internal/media/shared"
)

// Register 装配 music 三层并注册到 mux。
//
// ⚠️ 不接缓存装饰器: 本模块没有"筛选下拉选项"那一档全表聚合 (分类只有两个值, 写死在
// 契约里即可); 随机查询【绝不能】缓存 —— 缓存住的随机就不是随机了。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder) {
	svc := NewService(NewRepository(db), urlBuilder)
	path, handler := musicv1connect.NewMusicServiceHandler(NewAPI(svc))
	mux.Handle(path, handler)
}
