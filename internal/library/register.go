package library

import (
	"net/http"

	"connectrpc.com/connect"

	"gorm.io/gorm"

	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
)

// Register 装配 library 三层 (repo → service → API handler) 并注册到 mux。
//
// ⚠️ 三个下游依赖以接口注入 —— 单测里给假实现即可,
// ⛔ 不必为了测"什么算更新"而起 media 与 history 两个服务。
func Register(mux *http.ServeMux, db *gorm.DB, ep EpisodeSource, w WatchedSource, f FavoriteSource, voice VoiceSources) {
	repo := NewLibraryRepository(db)
	svc := NewLibraryService(repo, ep, w, f)
	api := NewLibraryAPI(svc, NewVoiceQueryService(voice))

	path, handler := NewLibraryHandler(api)
	mux.Handle(path, handler)
}

// NewLibraryHandler 构造 Connect handler —— 【装配拦截器的唯一一处】。
//
// ⭐⭐ 为什么单独抽出来: 测试必须走【与生产相同的构造路径】。
//
// ⚠️ 2026-09-10 我为那个 500 写回归测试时, 测试自己 new 了一个带拦截器的 handler
// ⇒ 它验证的是"拦截器这段逻辑对不对", 而【不是】"生产有没有装上它"。
// 而那个 bug 恰恰在装配上, 不在逻辑上。⛔ 把拦截器从 Register 里删掉, 那条测试照样绿。
//
// ⇒ 现在生产与测试共用本函数: 从这里拿掉拦截器, 测试【会红】。
func NewLibraryHandler(api *API) (string, http.Handler) {
	// ⛔ 不要退回"各 handler 自己调 callerCtx"的写法 —— 那正是那个 500 的成因。
	return libraryv1connect.NewLibraryServiceHandler(api,
		connect.WithInterceptors(CallerInterceptor()))
}
