package tag

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-go/gen/media/tag/v1/tagv1connect"
)

// Register 装配 tag 三层 (repo → service → API handler) 并注册到 mux。
//
// 注: 跟其他 5 资源的 Register 签名不同, tag 不依赖 urlBuilder
// (ISP 原则 — tag 没有 URL 拼接需求, 不假装依赖统一)。
func Register(mux *http.ServeMux, db *gorm.DB) {
	repo := NewRepository(db)
	svc := NewService(repo)
	api := NewAPI(svc)

	path, handler := tagv1connect.NewTagServiceHandler(api)
	mux.Handle(path, handler)
}
