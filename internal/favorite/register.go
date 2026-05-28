package favorite

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass-go/gen/favorite/v1/favoritev1connect"
	"github.com/bukahou/geass-go/internal/favorite/client"
)

// Register 装配 favorite 三层 (repo → service → API handler) 并注册到 mux。
//
// mediaClient 由 cmd/favorite/main.go 创建注入, 指向 media 服务地址。
// 跟 history.Register 签名一致 (都需要 mediaClient enrich)。
func Register(mux *http.ServeMux, db *gorm.DB, mediaClient client.MediaClient) {
	repo := NewRepository(db)
	svc := NewService(repo, mediaClient)
	api := NewAPI(svc)

	path, handler := favoritev1connect.NewFavoriteServiceHandler(api)
	mux.Handle(path, handler)
}
