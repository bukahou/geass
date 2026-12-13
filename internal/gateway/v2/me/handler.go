// Package me 实现 API v2 的个人层 —— 我与内容的关系。
//
// ⭐ 全部落在 history / favorite 两个服务上 (收藏与评分都在 favorite)。
// 每个端点对应一条固定的下游 RPC —— ⛔ 没有"看请求里有什么再决定调谁"的分发。
//
// ⚠️ 本包【不做】任何认证: 调用者身份由网关 rest_auth 验签后注入 header,
// 再由 client.WithForwardedMetadata 透传给下游, 下游按 metadata 里的 user_id
// 只操作自己的数据。⛔ 这里不读 user_id 也不做 ownership 判断 —— 那是下游的活,
// 在网关再判一次只会多出一个可能与下游不一致的地方。
package me

import (
	favoritev1connect "github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	historyv1connect "github.com/bukahou/geass/gen/history/v1/historyv1connect"
	"github.com/bukahou/geass/internal/gateway/client"
)

// Handler 实现 v2 StrictServerInterface 的 me 子集。
//
// ⭐ 三个字段都是 Connect 生成的【接口】, 所以单测可以直接塞假实现 ——
// ⛔ 不必为了测"继续观看该滤掉哪些条目"而起一个 history 服务。
type Handler struct {
	history  historyv1connect.HistoryServiceClient
	favorite favoritev1connect.FavoriteServiceClient
	media    *client.MediaClients
}

// NewHandler 构造 me BFF handler。
func NewHandler(
	history historyv1connect.HistoryServiceClient,
	favorite favoritev1connect.FavoriteServiceClient,
	media *client.MediaClients,
) *Handler {
	return &Handler{history: history, favorite: favorite, media: media}
}
