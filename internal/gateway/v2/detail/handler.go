// Package detail 实现 API v2 的详情层 —— 详情与播放合一的那一个端点。
//
// ⭐ 设计前提 (iOS 设计定稿): 点封面直接进入"详情+播放"合一的页面,
// ⛔ 没有单独的播放页。所以这里必须一次给全: 作品 + 分集 + 可点击属性 + 我的状态。
//
// ⚠️ "相关推荐"刻意【不在】这里 —— 它在 browse 的 related 端点, 单独一次请求。
// 推荐要扇出 2-4 个下游, 塞进来会让详情页首屏等最慢的那一个。
package detail

import (
	favoritev1connect "github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	historyv1connect "github.com/bukahou/geass/gen/history/v1/historyv1connect"
	libraryv1connect "github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	"github.com/bukahou/geass/internal/gateway/client"
)

// Handler 实现 v2 StrictServerInterface 的 detail 子集。
type Handler struct {
	media    *client.MediaClients
	history  historyv1connect.HistoryServiceClient
	favorite favoritev1connect.FavoriteServiceClient
	lib      libraryv1connect.LibraryServiceClient
}

// NewHandler 构造 detail BFF handler。
func NewHandler(
	media *client.MediaClients,
	history historyv1connect.HistoryServiceClient,
	favorite favoritev1connect.FavoriteServiceClient,
	lib libraryv1connect.LibraryServiceClient,
) *Handler {
	return &Handler{media: media, history: history, favorite: favorite, lib: lib}
}
