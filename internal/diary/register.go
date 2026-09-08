package diary

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/diary/v1/diaryv1connect"
	"github.com/bukahou/geass/internal/mediaclient"
)

// Register 装配 diary 三层 (repo → service → API handler) 并注册到 mux。
//
// 与 history.Register / favorite.Register 签名对称。
func Register(mux *http.ServeMux, db *gorm.DB, media mediaclient.MediaClient) {
	repo := NewDiaryRepository(db)
	svc := NewDiaryService(repo, media)
	api := NewDiaryAPI(svc)

	path, handler := diaryv1connect.NewDiaryServiceHandler(api)
	mux.Handle(path, handler)
}
