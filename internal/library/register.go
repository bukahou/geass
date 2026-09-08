package library

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
)

// Register 装配 library 三层 (repo → service → API handler) 并注册到 mux。
//
// ⚠️ 三个下游依赖以接口注入 —— 单测里给假实现即可,
// ⛔ 不必为了测"什么算更新"而起 media 与 history 两个服务。
func Register(mux *http.ServeMux, db *gorm.DB, ep EpisodeSource, w WatchedSource, f FavoriteSource) {
	repo := NewLibraryRepository(db)
	svc := NewLibraryService(repo, ep, w, f)
	api := NewLibraryAPI(svc)

	path, handler := libraryv1connect.NewLibraryServiceHandler(api)
	mux.Handle(path, handler)
}
