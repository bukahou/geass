package av

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-go/gen/media/av/v1/avv1connect"
	"github.com/bukahou/geass-go/internal/media/shared"
)

// Register 装配 av 三层并注册到 mux。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder) {
	repo := NewRepository(db)
	svc := NewService(repo, urlBuilder)
	api := NewAPI(svc)

	path, handler := avv1connect.NewAVServiceHandler(api)
	mux.Handle(path, handler)
}
