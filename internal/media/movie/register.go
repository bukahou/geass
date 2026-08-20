package movie

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/media/movie/v1/moviev1connect"
	"github.com/bukahou/geass-v3/internal/media/shared"
)

// Register 装配 movie 三层并注册到 mux。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder) {
	repo := NewRepository(db)
	svc := NewService(repo, urlBuilder)
	api := NewAPI(svc)

	path, handler := moviev1connect.NewMovieServiceHandler(api)
	mux.Handle(path, handler)
}
