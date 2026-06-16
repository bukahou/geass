package album

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/gen/media/album/v1/albumv1connect"
	"github.com/bukahou/geass-v3/internal/media/shared"
)

// Register 装配 album 三层 (repo → service → API handler) 并注册到 mux。
//
// Album + Track 共用一个 Repository / Service / API (业务强绑定, 跟 anime+episode 不同的是
// 业务焦点是 track 而非 album)。
func Register(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder) {
	repo := NewRepository(db)
	svc := NewService(repo, urlBuilder)
	api := NewAPI(svc)

	path, handler := albumv1connect.NewAlbumServiceHandler(api)
	mux.Handle(path, handler)
}
