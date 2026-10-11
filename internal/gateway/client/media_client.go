// media_client.go 是 gateway BFF 调 media 服务的 Connect client (anime 资源)。
//
// 设计:
//   - gateway BFF 不再用 httputil.ReverseProxy 透传, 而是用 Connect client 调下游,
//     拿到 proto 响应后由各 feature 的 mapper 转成对外 DTO。
//   - 暴露原始 Connect client (animev1connect.AnimeServiceClient), handler 直接用,
//     不再包一层 Facade interface: 下游 RPC 已是契约, 二次封装是冗余。
//   - metadata 注入: gateway middleware 把 X-User-Id 放在 HTTP header,
//     这里提供 helper 把它写进 Connect outgoing request header (下游收为 metadata)。
package client

import (
	"context"
	"net/http"
	"time"

	otelx "github.com/bukahou/geass/pkg/otel"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/gen/media/album/v1/albumv1connect"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	"github.com/bukahou/geass/gen/media/clip/v1/clipv1connect"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	"github.com/bukahou/geass/gen/media/music/v1/musicv1connect"
	"github.com/bukahou/geass/gen/media/tag/v1/tagv1connect"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
)

// MediaClients 聚合 media 服务下所有资源的 Connect client。
//
// media 进程内含 anime/drama/av/uraanime/album/tag 6 个 service,
// 共用一个 baseURL (media:9002)。v1 先接 anime, 其余随样板复制时补。
type MediaClients struct {
	Anime    animev1connect.AnimeServiceClient
	Drama    dramav1connect.DramaServiceClient
	Tag      tagv1connect.TagServiceClient
	Album    albumv1connect.AlbumServiceClient
	Av       avv1connect.AVServiceClient
	UraAnime uraanimev1connect.UraAnimeServiceClient
	Threed   threedv1connect.ThreedServiceClient
	Clip     clipv1connect.ClipServiceClient
	Movie    moviev1connect.MovieServiceClient
	Voice    voicev1connect.VoiceServiceClient
	// Music 读【新表】music_* (2026-09-16 起 v2 的音乐走它)。
	// ⚠️ Album 仍在, 读旧表 albums/tracks, 只给 v1 (web)。旧表以后随 web 重构一起退役。
	Music musicv1connect.MusicServiceClient
}

// NewMediaClients 构造 media 下游 client (共用 baseURL)。
func NewMediaClients(baseURL string) *MediaClients {
	httpClient := otelx.NewHTTPClient(10 * time.Second)
	return &MediaClients{
		Anime:    animev1connect.NewAnimeServiceClient(httpClient, baseURL),
		Drama:    dramav1connect.NewDramaServiceClient(httpClient, baseURL),
		Tag:      tagv1connect.NewTagServiceClient(httpClient, baseURL),
		Album:    albumv1connect.NewAlbumServiceClient(httpClient, baseURL),
		Av:       avv1connect.NewAVServiceClient(httpClient, baseURL),
		UraAnime: uraanimev1connect.NewUraAnimeServiceClient(httpClient, baseURL),
		Threed:   threedv1connect.NewThreedServiceClient(httpClient, baseURL),
		Clip:     clipv1connect.NewClipServiceClient(httpClient, baseURL),
		Movie:    moviev1connect.NewMovieServiceClient(httpClient, baseURL),
		Voice:    voicev1connect.NewVoiceServiceClient(httpClient, baseURL),
		Music:    musicv1connect.NewMusicServiceClient(httpClient, baseURL),
	}
}

// forwardedHeaders 是 gateway 验签后注入、需透传给下游的 header。
// 跟 middleware.MetadataKey* 常量对应 (避免循环 import, 这里直接写字面量)。
//
// ⭐ 它是【白名单】而不是黑名单, 这一点是对的且要保持:
// 中间件已在入口剥离伪造头, 这里再限定只透传认识的几个 —— 两道独立的防线。
//
// ⚠️ 2026-09-05 差点因此出一个静默故障: 权限模型上线时忘了把
// X-User-Permissions 加进来, 而 admin 服务正是读这个头做授权判定 ——
// 表现会是【管理台全线 403】。
// ⭐ 值得注意的是它失败的【方向】: 因为是白名单, 漏加一个头的后果是
// "拒绝"而不是"泄漏"。黑名单漏一条就是反过来。
var forwardedHeaders = []string{
	"X-User-Id",
	"X-User-Permissions",
	"X-User-Name",
	"X-Session-Id",
	// ⛔ X-User-Role 已废弃且【刻意不在此列】—— 权限模型上线后没有任何
	// 地方注入它, 透传它只会让尚未改完的下游读到一个必然为空的值。
}

// userIDHeader 是携带 X-User-Id 的 context key 透传载体。
// gateway handler 从 *http.Request.Header 取出, 经此 helper 注入 Connect 请求。
type forwardKey struct{}

// WithForwardedMetadata 把 HTTP 请求里 gateway 注入的用户 header 存进 context,
// 供后续 NewMediaRequest 透传给下游。
//
// 用法 (handler 里):
//
//	ctx = client.WithForwardedMetadata(ctx, r.Header)
//	resp, err := mc.Anime.GetByID(ctx, client.NewMediaRequest(ctx, &animev1.GetByIDRequest{Id: 1}))
func WithForwardedMetadata(ctx context.Context, h http.Header) context.Context {
	md := map[string]string{}
	for _, k := range forwardedHeaders {
		if v := h.Get(k); v != "" {
			md[k] = v
		}
	}
	if len(md) == 0 {
		return ctx
	}
	return context.WithValue(ctx, forwardKey{}, md)
}

// ForwardedUserID 取 context 里暂存的调用者 id (网关验签后注入的 X-User-Id)。
//
// ⚠️ 仅用于【网关自己需要按用户分流】的场合 (如"今天一部"的确定性种子)。
// ⛔ 不得用它在网关做 ownership 判断 —— 那是下游 service 的职责,
// 两处各判一次只会多出一个可能与下游不一致的地方 (见 CLAUDE.md 认证边界)。
func ForwardedUserID(ctx context.Context) string {
	md, ok := ctx.Value(forwardKey{}).(map[string]string)
	if !ok {
		return ""
	}
	return md["X-User-Id"]
}

// NewMediaRequest 包装一个 Connect 请求, 并把 context 里暂存的用户 metadata
// 写进 outgoing header (下游 Connect 服务收为 req.Header().Get("x-user-id"))。
func NewMediaRequest[T any](ctx context.Context, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if md, ok := ctx.Value(forwardKey{}).(map[string]string); ok {
		for k, v := range md {
			req.Header().Set(k, v)
		}
	}
	return req
}
