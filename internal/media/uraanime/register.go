package uraanime

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-go/gen/media/uraanime/v1/uraanimev1connect"
	"github.com/bukahou/geass-go/internal/media/shared"
)

// Register 装配 uraanime 三层并注册到 mux。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder) {
	repo := NewRepository(db)
	svc := NewService(repo, urlBuilder)
	api := NewAPI(svc)

	path, handler := uraanimev1connect.NewUraAnimeServiceHandler(api)
	mux.Handle(path, handler)
}
