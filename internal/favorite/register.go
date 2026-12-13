package favorite

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	client "github.com/bukahou/geass/internal/mediaclient"
)

// Register 装配 favorite 三层 (repo → service → API handler; 收藏与评分各一套 repo / service) 并注册到 mux。
//
// mediaClient 由 cmd/favorite/main.go 创建注入, 指向 media 服务地址。
// 跟 history.Register 签名一致 (都需要 mediaClient enrich)。
func Register(mux *http.ServeMux, db *gorm.DB, mediaClient client.MediaClient) {
	repo := NewRepository(db)
	svc := NewService(repo, mediaClient)
	ratings := NewRatingService(NewRatingRepository(db))
	api := NewAPI(svc, ratings)

	path, handler := favoritev1connect.NewFavoriteServiceHandler(api)
	mux.Handle(path, handler)
}
