package history

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	client "github.com/bukahou/geass/internal/mediaclient"
)

// Register 装配 history 三层 (repo → service → API handler) 并注册到 mux。
//
// mediaClient 由 cmd/history/main.go 创建注入, 指向 media 服务地址 (本地 http://localhost:9002)。
// 跟 media 服务的 Register 签名不同 (history 多了 mediaClient 依赖, 因为要跨服务 enrich)。
func Register(mux *http.ServeMux, db *gorm.DB, mediaClient client.MediaClient) {
	repo := NewRepository(db)
	// ⭐ 观看日志与 history 同库同事务边界, 所以共用一个 *gorm.DB。
	svc := NewService(repo, mediaClient, NewWatchLogStore(db))
	api := NewAPI(svc)

	path, handler := historyv1connect.NewHistoryServiceHandler(api)
	mux.Handle(path, handler)
}
