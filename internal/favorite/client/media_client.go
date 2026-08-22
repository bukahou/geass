// Package client 封装 favorite 服务对外的跨服务调用 (目前仅 media)。
//
// 设计目标:
//   - 把 4 个 media subservice (anime/drama/av/uraanime) 统一为单一 MediaClient 接口
//   - 调用方 (service 层) 不需要关心 mediaType 路由到哪个 Connect client
//   - MediaInfo 是 favorite 专用的轻量视图, 不污染 media 资源原始 proto
//
// 注: 跟 internal/history/client/media_client.go 内容一致 (第 2 次复制),
// Go internal 不能跨服务 import, 第 3 次复制时考虑上提到 internal/mediaclient/。
package client

import (
	"context"
	"fmt"
	"time"

	otelx "github.com/bukahou/geass-v3/pkg/otel"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass-v3/gen/media/anime/v1"
	"github.com/bukahou/geass-v3/gen/media/anime/v1/animev1connect"
	avv1 "github.com/bukahou/geass-v3/gen/media/av/v1"
	"github.com/bukahou/geass-v3/gen/media/av/v1/avv1connect"
	clipv1 "github.com/bukahou/geass-v3/gen/media/clip/v1"
	"github.com/bukahou/geass-v3/gen/media/clip/v1/clipv1connect"
	dramav1 "github.com/bukahou/geass-v3/gen/media/drama/v1"
	"github.com/bukahou/geass-v3/gen/media/drama/v1/dramav1connect"
	moviev1 "github.com/bukahou/geass-v3/gen/media/movie/v1"
	"github.com/bukahou/geass-v3/gen/media/movie/v1/moviev1connect"
	threedv1 "github.com/bukahou/geass-v3/gen/media/threed/v1"
	"github.com/bukahou/geass-v3/gen/media/threed/v1/threedv1connect"
	uraanimev1 "github.com/bukahou/geass-v3/gen/media/uraanime/v1"
	"github.com/bukahou/geass-v3/gen/media/uraanime/v1/uraanimev1connect"
)

// MediaInfo 是 favorite 视图用的轻量 media 元数据。
// 跟 media 资源原始 proto 解耦, 不重复完整字段。
type MediaInfo struct {
	ID        int64
	Title     string
	CoverURL  string
	MediaType string
}

// MediaClient 是按 mediaType 路由到 4 个 media subservice 的统一门面。
type MediaClient interface {
	// BatchGetByType 按 mediaType + ids 批量取 MediaInfo。
	// 找不到的 ID 在返回 map 中缺失 (不报错)。
	BatchGetByType(ctx context.Context, mediaType string, ids []int64) (map[int64]*MediaInfo, error)
}

type mediaClient struct {
	anime    animev1connect.AnimeServiceClient
	drama    dramav1connect.DramaServiceClient
	av       avv1connect.AVServiceClient
	uraAnime uraanimev1connect.UraAnimeServiceClient
	threed   threedv1connect.ThreedServiceClient
	clip     clipv1connect.ClipServiceClient
	movie    moviev1connect.MovieServiceClient
}

// NewMediaClient 工厂构造。baseURL 是 media 服务 HTTP/2 地址 (本地 http://localhost:9002)。
func NewMediaClient(baseURL string) MediaClient {
	httpClient := otelx.NewHTTPClient(10 * time.Second)

	return &mediaClient{
		anime:    animev1connect.NewAnimeServiceClient(httpClient, baseURL),
		drama:    dramav1connect.NewDramaServiceClient(httpClient, baseURL),
		av:       avv1connect.NewAVServiceClient(httpClient, baseURL),
		uraAnime: uraanimev1connect.NewUraAnimeServiceClient(httpClient, baseURL),
		threed:   threedv1connect.NewThreedServiceClient(httpClient, baseURL),
		clip:     clipv1connect.NewClipServiceClient(httpClient, baseURL),
		movie:    moviev1connect.NewMovieServiceClient(httpClient, baseURL),
	}
}

func (c *mediaClient) BatchGetByType(ctx context.Context, mediaType string, ids []int64) (map[int64]*MediaInfo, error) {
	if len(ids) == 0 {
		return map[int64]*MediaInfo{}, nil
	}

	switch mediaType {
	case "anime":
		return c.batchGetAnime(ctx, ids)
	case "drama":
		return c.batchGetDrama(ctx, ids)
	case "av":
		return c.batchGetAV(ctx, ids)
	case "ura_anime":
		return c.batchGetUraAnime(ctx, ids)
	case "threed":
		return c.batchGetThreed(ctx, ids)
	case "movie":
		return c.batchGetMovie(ctx, ids)
	case "clip":
		return c.batchGetClip(ctx, ids)
	default:
		return nil, fmt.Errorf("不支持的 mediaType: %s", mediaType)
	}
}

// ============ 各 mediaType 的 batch get 实现 ============

func (c *mediaClient) batchGetAnime(ctx context.Context, ids []int64) (map[int64]*MediaInfo, error) {
	req := connect.NewRequest(&animev1.ListByIDsRequest{Ids: ids})

	resp, err := c.anime.ListByIDs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 anime.ListByIDs 失败: %w", err)
	}

	result := make(map[int64]*MediaInfo, len(resp.Msg.Items))
	for _, a := range resp.Msg.Items {
		result[a.GetId()] = animeToInfo(a)
	}
	return result, nil
}

func (c *mediaClient) batchGetDrama(ctx context.Context, ids []int64) (map[int64]*MediaInfo, error) {
	req := connect.NewRequest(&dramav1.ListByIDsRequest{Ids: ids})

	resp, err := c.drama.ListByIDs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 drama.ListByIDs 失败: %w", err)
	}

	result := make(map[int64]*MediaInfo, len(resp.Msg.Items))
	for _, d := range resp.Msg.Items {
		result[d.GetId()] = dramaToInfo(d)
	}
	return result, nil
}

func (c *mediaClient) batchGetAV(ctx context.Context, ids []int64) (map[int64]*MediaInfo, error) {
	req := connect.NewRequest(&avv1.ListByIDsRequest{Ids: ids})

	resp, err := c.av.ListByIDs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 av.ListByIDs 失败: %w", err)
	}

	result := make(map[int64]*MediaInfo, len(resp.Msg.Items))
	for _, a := range resp.Msg.Items {
		result[a.GetId()] = avToInfo(a)
	}
	return result, nil
}

func (c *mediaClient) batchGetUraAnime(ctx context.Context, ids []int64) (map[int64]*MediaInfo, error) {
	req := connect.NewRequest(&uraanimev1.ListByIDsRequest{Ids: ids})

	resp, err := c.uraAnime.ListByIDs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 uraanime.ListByIDs 失败: %w", err)
	}

	result := make(map[int64]*MediaInfo, len(resp.Msg.Items))
	for _, u := range resp.Msg.Items {
		result[u.GetId()] = uraAnimeToInfo(u)
	}
	return result, nil
}

func (c *mediaClient) batchGetThreed(ctx context.Context, ids []int64) (map[int64]*MediaInfo, error) {
	req := connect.NewRequest(&threedv1.ListByIDsRequest{Ids: ids})

	resp, err := c.threed.ListByIDs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 threed.ListByIDs 失败: %w", err)
	}

	result := make(map[int64]*MediaInfo, len(resp.Msg.Items))
	for _, t := range resp.Msg.Items {
		result[t.GetId()] = threedToInfo(t)
	}
	return result, nil
}

func (c *mediaClient) batchGetClip(ctx context.Context, ids []int64) (map[int64]*MediaInfo, error) {
	req := connect.NewRequest(&clipv1.ListByIDsRequest{Ids: ids})

	resp, err := c.clip.ListByIDs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 clip.ListByIDs 失败: %w", err)
	}

	result := make(map[int64]*MediaInfo, len(resp.Msg.Items))
	for _, cl := range resp.Msg.Items {
		result[cl.GetId()] = clipToInfo(cl)
	}
	return result, nil
}

// ============ proto → MediaInfo 转换 ============
//
// 每个资源主标题不同 (业务约定):
//   - anime: title_jp (日文优先)
//   - drama: title_cn (中文优先)
//   - av: code + title (番号 + 描述, 业务最有意义)
//   - uraanime: title_jp

func animeToInfo(a *animev1.Anime) *MediaInfo {
	if a == nil {
		return nil
	}
	return &MediaInfo{
		ID:        a.GetId(),
		Title:     a.GetTitleJp(),
		CoverURL:  a.GetCoverUrl(),
		MediaType: "anime",
	}
}

func dramaToInfo(d *dramav1.Drama) *MediaInfo {
	if d == nil {
		return nil
	}
	return &MediaInfo{
		ID:        d.GetId(),
		Title:     d.GetTitleCn(),
		CoverURL:  d.GetCoverUrl(),
		MediaType: "drama",
	}
}

func avToInfo(a *avv1.AV) *MediaInfo {
	if a == nil {
		return nil
	}
	title := a.GetCode()
	if a.GetTitle() != "" {
		title = a.GetCode() + " " + a.GetTitle()
	}
	return &MediaInfo{
		ID:        a.GetId(),
		Title:     title,
		CoverURL:  a.GetCoverUrl(),
		MediaType: "av",
	}
}

func uraAnimeToInfo(u *uraanimev1.UraAnime) *MediaInfo {
	if u == nil {
		return nil
	}
	return &MediaInfo{
		ID:        u.GetId(),
		Title:     u.GetTitleJp(),
		CoverURL:  u.GetCoverUrl(),
		MediaType: "ura_anime",
	}
}

func threedToInfo(t *threedv1.Threed) *MediaInfo {
	if t == nil {
		return nil
	}
	return &MediaInfo{
		ID:        t.GetId(),
		Title:     t.GetTitle(),
		CoverURL:  t.GetCoverUrl(),
		MediaType: "threed",
	}
}

func clipToInfo(c *clipv1.Clip) *MediaInfo {
	if c == nil {
		return nil
	}
	return &MediaInfo{
		ID:        c.GetId(),
		Title:     c.GetTitle(),
		CoverURL:  c.GetCoverUrl(),
		MediaType: "clip",
	}
}

func (c *mediaClient) batchGetMovie(ctx context.Context, ids []int64) (map[int64]*MediaInfo, error) {
	req := connect.NewRequest(&moviev1.ListByIDsRequest{Ids: ids})

	resp, err := c.movie.ListByIDs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 movie.ListByIDs 失败: %w", err)
	}

	result := make(map[int64]*MediaInfo, len(resp.Msg.Items))
	for _, m := range resp.Msg.Items {
		result[m.GetId()] = movieToInfo(m)
	}
	return result, nil
}

// movieToInfo 电影主标题取 title_cn (中文名; 原名在详情页才展示)。
func movieToInfo(m *moviev1.Movie) *MediaInfo {
	if m == nil {
		return nil
	}
	return &MediaInfo{
		ID:        m.GetId(),
		Title:     m.GetTitleCn(),
		CoverURL:  m.GetCoverUrl(),
		MediaType: "movie",
	}
}
