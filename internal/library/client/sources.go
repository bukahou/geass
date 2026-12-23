// Package client 是 library 对下游的三个只读依赖。
//
// ⭐ library 调下游是【有意】的: "什么算更新"是业务规则, 而它需要
// media 的最新集数 × history 的已看集数。⛔ 那条规则不该在网关 ——
// 网关只做扇出与拼装。
package client

import (
	"context"
	"time"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	"github.com/bukahou/geass/gen/media/clip/v1/clipv1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	"github.com/bukahou/geass/internal/library"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/identity"
	otelx "github.com/bukahou/geass/pkg/otel"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// EpisodeClient 按 mediaType 取"站内最新第几集"。
//
// ⚠️ 只覆盖【可追】的五个类型 (anime/drama/ura_anime/threed/clip) ——
// 电影与专辑没有"下一集", service 层已经挡住了。
type EpisodeClient struct {
	anime    animev1connect.AnimeServiceClient
	drama    dramav1connect.DramaServiceClient
	uraAnime uraanimev1connect.UraAnimeServiceClient
	threed   threedv1connect.ThreedServiceClient
	clip     clipv1connect.ClipServiceClient
}

// NewEpisodeClient 构造 media 侧的集数查询。
func NewEpisodeClient(baseURL string) *EpisodeClient {
	h := otelx.NewHTTPClient(10 * time.Second)
	return &EpisodeClient{
		anime:    animev1connect.NewAnimeServiceClient(h, baseURL),
		drama:    dramav1connect.NewDramaServiceClient(h, baseURL),
		uraAnime: uraanimev1connect.NewUraAnimeServiceClient(h, baseURL),
		threed:   threedv1connect.NewThreedServiceClient(h, baseURL),
		clip:     clipv1connect.NewClipServiceClient(h, baseURL),
	}
}

var _ library.EpisodeSource = (*EpisodeClient)(nil)

// LatestEpisodes 批量取每部作品站内最新集数。
//
// ⚠️ 用各类型已有的 ListByIDs 一次拿回, ⛔ 不为每部作品各打一次 GetByID ——
// 一个人追几十部, 那就是几十次往返。
// ⚠️ 查不到的 id 在返回 map 里【缺失】而不是 0 —— 缺失与"确实是 0 集"是两回事。
func (c *EpisodeClient) LatestEpisodes(ctx context.Context, mediaType string, ids []int64) (map[int64]library.MediaMeta, error) {
	if len(ids) == 0 {
		return map[int64]library.MediaMeta{}, nil
	}
	out := map[int64]library.MediaMeta{}
	//mediatype:except movie album song av voice -- 没有「下一集」, 不问最新集数
	switch mediaType {
	case mediatype.Anime:
		r, err := c.anime.ListByIDs(ctx, connect.NewRequest(&animev1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		for _, x := range r.Msg.GetItems() {
			out[x.GetId()] = library.MediaMeta{LatestEpisode: x.GetTotalEpisodes(), UpdatedAt: rfc3339(x.GetUpdatedAt())}
		}
	case mediatype.Drama:
		r, err := c.drama.ListByIDs(ctx, connect.NewRequest(&dramav1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		for _, x := range r.Msg.GetItems() {
			out[x.GetId()] = library.MediaMeta{LatestEpisode: x.GetTotalEpisodes(), UpdatedAt: rfc3339(x.GetUpdatedAt())}
		}
	case mediatype.UraAnime:
		r, err := c.uraAnime.ListByIDs(ctx, connect.NewRequest(&uraanimev1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		for _, x := range r.Msg.GetItems() {
			// ⚠️ 里番有两处特例:
			//   1. 2026-09-12 起【没有集数字段】—— episodes 列已删 (重建前全是 1),
			//      而 volume 是"第几卷"不是"共几集", ⛔ 不可顶替 ⇒ LatestEpisode 留零值。
			//      后果: 里番的"追番更新提醒"恒不触发 —— 它本来也只对多集连载有意义。
			//   2. 下游记录【没有 updated_at】⇒ latestAt 在这个类型上必然缺失。
			out[x.GetId()] = library.MediaMeta{}
		}
	case mediatype.Threed:
		r, err := c.threed.ListByIDs(ctx, connect.NewRequest(&threedv1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		for _, x := range r.Msg.GetItems() {
			out[x.GetId()] = library.MediaMeta{LatestEpisode: x.GetTotalEpisodes(), UpdatedAt: rfc3339(x.GetUpdatedAt())}
		}
	case mediatype.Clip:
		r, err := c.clip.ListByIDs(ctx, connect.NewRequest(&clipv1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		for _, x := range r.Msg.GetItems() {
			out[x.GetId()] = library.MediaMeta{LatestEpisode: x.GetTotalEpisodes(), UpdatedAt: rfc3339(x.GetUpdatedAt())}
		}
	}
	// ⚠️ 不认识的类型返回空 map 而不是报错 —— service 层已按白名单挡过,
	// 走到这里说明有人加了新类型忘了在这里补, 那时"没有更新"好过整段 500。
	return out, nil
}

// WatchedClient 从 history 取"我看到第几集"。
type WatchedClient struct {
	history historyv1connect.HistoryServiceClient
}

// NewWatchedClient 构造 history 侧的已看集数查询。
func NewWatchedClient(baseURL string) *WatchedClient {
	return &WatchedClient{history: historyv1connect.NewHistoryServiceClient(
		otelx.NewHTTPClient(10*time.Second), baseURL)}
}

var _ library.WatchedSource = (*WatchedClient)(nil)

// withCaller 给出站请求带上调用者身份。
//
// ⛔ 取不到就【不设置】, 让下游按缺失拒绝 —— 设置一个空 header 会让下游
// 去解析空串, 而那条路径的错误信息说不清问题出在哪一跳。
func withCaller[T any](ctx context.Context, msg *T) *connect.Request[T] {
	r := connect.NewRequest(msg)
	if id := library.CallerID(ctx); id != "" {
		r.Header().Set(identity.HeaderUserID, id)
	}
	return r
}

// WatchedEpisodes 批量取各作品最近看的那一集的集号 (history.List 每部作品一条)。
//
// ⚠️ 现有 history 没有批量按 id 取进度的 RPC, 所以这里【拉一页历史再挑】——
// ⛔ 不为每部作品各打一次 GetProgress: 那是几十次往返。
// ⚠️ 代价是只覆盖最近看过的 200 部作品; 追了很久没看的番会被算成"没看过"(0),
// 于是它会出现在"更新了"里 —— 那正是应该提醒的情况, 所以这个偏差是安全的方向。
func (c *WatchedClient) WatchedEpisodes(ctx context.Context, mediaType string, ids []int64) (map[int64]int32, error) {
	want := make(map[int64]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	out := map[int64]int32{}
	r, err := c.history.List(ctx, withCaller(ctx, &historyv1.ListRequest{
		MediaType: mediaType, Page: 1, PageSize: 200,
	}))
	if err != nil {
		return nil, err
	}
	for _, it := range r.Msg.GetPage().GetItems() {
		if !want[it.GetMediaId()] {
			continue
		}
		if ep := it.GetEpisode(); ep > out[it.GetMediaId()] {
			out[it.GetMediaId()] = ep
		}
	}
	return out, nil
}

// FavoriteClient 给 auto 片单"我的收藏"取成员。
type FavoriteClient struct {
	favorite favoritev1connect.FavoriteServiceClient
}

// NewFavoriteClient 构造 favorite 侧的查询。
func NewFavoriteClient(baseURL string) *FavoriteClient {
	return &FavoriteClient{favorite: favoritev1connect.NewFavoriteServiceClient(
		otelx.NewHTTPClient(10*time.Second), baseURL)}
}

var _ library.FavoriteSource = (*FavoriteClient)(nil)

// ListFavorites 取收藏列表 (全类型)。
func (c *FavoriteClient) ListFavorites(ctx context.Context, limit int) ([]library.MediaRef, error) {
	r, err := c.favorite.List(ctx, withCaller(ctx, &favoritev1.ListRequest{
		Page: 1, PageSize: int32(limit),
	}))
	if err != nil {
		return nil, err
	}
	items := r.Msg.GetPage().GetItems()
	out := make([]library.MediaRef, 0, len(items))
	for _, it := range items {
		out = append(out, library.MediaRef{MediaType: it.GetMediaType(), MediaID: it.GetMediaId()})
	}
	return out, nil
}

// rfc3339 把 proto 时间戳转成串; nil 或零值返回空串。
//
// ⛔ 零值不能透出去 —— 客户端会把它渲染成 1970 年, 那比"没有这个字段"更糟。
func rfc3339(ts *timestamppb.Timestamp) string {
	if ts == nil || !ts.IsValid() || ts.AsTime().IsZero() {
		return ""
	}
	return ts.AsTime().Format(time.RFC3339)
}
