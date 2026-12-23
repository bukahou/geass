// Package mediaclient 是【个人层各服务】(history / favorite / diary) 共用的
// media 查询门面。
//
// # ⭐ 为什么它在这里而不是各服务自己一份
//
// 三个服务都要做同一件事: 拿到一批 (mediaType, id), 换回标题与封面, 用来给
// 列表 enrich。这段路由 (按类型到各 media subservice) 曾被【逐字复制两遍】——
// 原文件顶部留着一句"第 3 次复制时考虑上提到 internal/mediaclient/"。
// diary 就是第三次, 所以现在提上来 (全局约定: 复制 3 次必抽象)。
//
// # ⚠️ 它为什么不在 pkg/
//
// pkg/ 只放横切关注点。这里有业务知识 —— mediaType 白名单、哪个类型归哪个
// subservice、"找不到就缺失而不是报错"的降级约定。⛔ 那些不该出现在 pkg/。
//
// # ⚠️ 它不是"通用 media SDK"
//
// 只提供【批量取轻量视图】这一个能力。要完整详情请各自调 media 的 GetByID ——
// ⛔ 不要因为这里已经有一堆 client 就往上加方法, 那会让它变成万能桶。
package mediaclient

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bukahou/geass/internal/mediatype"
	otelx "github.com/bukahou/geass/pkg/otel"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	"github.com/bukahou/geass/gen/media/clip/v1/clipv1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	"github.com/bukahou/geass/internal/cardmeta"
	"github.com/bukahou/geass/internal/mediatitle"
)

// MediaInfo 是个人层列表 (历史 / 收藏 / 日记) 补全用的轻量 media 元数据: 刚好够画一张卡。
// 跟 media 资源原始 proto 解耦, 不重复完整字段。
type MediaInfo struct {
	ID        int64
	Title     string
	CoverURL  string
	MediaType string
	// BackdropURL 横版图完整 URL: movie / drama 是横版剧照, av / uraanime / threed 是第一张剧照; 没有时为空串。
	BackdropURL string
	// Meta 卡片副标题字段 (发行日 / 评分 / 总集数 / 是否完结 / 片长)。
	// 哪类型给哪几项由 cardmeta 决定, 与网关浏览卡片同一出处 —— ⛔ 不在这里挑字段。
	Meta cardmeta.Meta
}

// ErrUnsupportedMediaType 这个类型没有对应的 media 服务 —— 没有东西可取, 重试也不会有 (不是「这次没取到」)。
var ErrUnsupportedMediaType = errors.New("不支持的 mediaType")

// MediaClient 是按 mediaType 路由到各 media subservice 的统一门面。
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
	voice    voicev1connect.VoiceServiceClient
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
		voice:    voicev1connect.NewVoiceServiceClient(httpClient, baseURL),
	}
}

func (c *mediaClient) BatchGetByType(ctx context.Context, mediaType string, ids []int64) (map[int64]*MediaInfo, error) {
	if len(ids) == 0 {
		return map[int64]*MediaInfo{}, nil
	}

	//mediatype:except album song -- 历史与收藏不收音乐
	switch mediaType {
	case mediatype.Anime:
		return c.batchGetAnime(ctx, ids)
	case mediatype.Drama:
		return c.batchGetDrama(ctx, ids)
	case mediatype.AV:
		return c.batchGetAV(ctx, ids)
	case mediatype.UraAnime:
		return c.batchGetUraAnime(ctx, ids)
	case mediatype.Threed:
		return c.batchGetThreed(ctx, ids)
	case mediatype.Movie:
		return c.batchGetMovie(ctx, ids)
	case mediatype.Clip:
		return c.batchGetClip(ctx, ids)
	case mediatype.Voice:
		return c.batchGetVoice(ctx, ids)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedMediaType, mediaType)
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
// 主标题:
//   - anime / drama / movie: 走 mediatitle (与网关浏览卡片同一条回落规则, 中文优先)
//   - av: code + title (番号 + 描述, 业务最有意义)
//   - uraanime: title_jp
//   - voice: title (没有封面)

func animeToInfo(a *animev1.Anime) *MediaInfo {
	if a == nil {
		return nil
	}
	return &MediaInfo{
		ID:        a.GetId(),
		Title:     mediatitle.Anime(a),
		CoverURL:  a.GetCoverUrl(),
		MediaType: mediatype.Anime,
		Meta:      cardmeta.Anime(a),
	}
}

func dramaToInfo(d *dramav1.Drama) *MediaInfo {
	if d == nil {
		return nil
	}
	return &MediaInfo{
		ID:          d.GetId(),
		Title:       mediatitle.Drama(d),
		CoverURL:    d.GetCoverUrl(),
		MediaType:   mediatype.Drama,
		BackdropURL: d.GetBackdropUrl(),
		Meta:        cardmeta.Drama(d),
	}
}

func avToInfo(a *avv1.AV) *MediaInfo {
	if a == nil {
		return nil
	}
	return &MediaInfo{
		ID:          a.GetId(),
		Title:       mediatitle.AV(a),
		CoverURL:    a.GetCoverUrl(),
		MediaType:   mediatype.AV,
		BackdropURL: a.GetBackdropUrl(),
		Meta:        cardmeta.AV(a),
	}
}

func uraAnimeToInfo(u *uraanimev1.UraAnime) *MediaInfo {
	if u == nil {
		return nil
	}
	return &MediaInfo{
		ID:          u.GetId(),
		Title:       u.GetTitleJp(),
		CoverURL:    u.GetCoverUrl(),
		MediaType:   mediatype.UraAnime,
		BackdropURL: u.GetBackdropUrl(),
		Meta:        cardmeta.UraAnime(u),
	}
}

func threedToInfo(t *threedv1.Threed) *MediaInfo {
	if t == nil {
		return nil
	}
	return &MediaInfo{
		ID:          t.GetId(),
		Title:       t.GetTitle(),
		CoverURL:    t.GetCoverUrl(),
		MediaType:   mediatype.Threed,
		BackdropURL: t.GetBackdropUrl(),
		Meta:        cardmeta.Threed(t),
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
		MediaType: mediatype.Clip,
		Meta:      cardmeta.Clip(c),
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

// movieToInfo 电影主标题走 mediatitle (中文名, 没有时回落原名)。
func movieToInfo(m *moviev1.Movie) *MediaInfo {
	if m == nil {
		return nil
	}
	return &MediaInfo{
		ID:          m.GetId(),
		Title:       mediatitle.Movie(m),
		CoverURL:    m.GetCoverUrl(),
		MediaType:   mediatype.Movie,
		BackdropURL: m.GetBackdropUrl(),
		Meta:        cardmeta.Movie(m),
	}
}

func (c *mediaClient) batchGetVoice(ctx context.Context, ids []int64) (map[int64]*MediaInfo, error) {
	req := connect.NewRequest(&voicev1.ListByIDsRequest{Ids: ids})

	resp, err := c.voice.ListByIDs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("调 voice.ListByIDs 失败: %w", err)
	}

	result := make(map[int64]*MediaInfo, len(resp.Msg.Items))
	for _, v := range resp.Msg.Items {
		result[v.GetId()] = voiceToInfo(v)
	}
	return result, nil
}

// voiceToInfo 音声【没有封面】: CoverURL 留空串 (契约: 空串 = 这一类没有封面, 客户端画徽记);
// 卡片字段整份取 cardmeta.Voice, 与浏览卡片同一出处。
func voiceToInfo(v *voicev1.Voice) *MediaInfo {
	if v == nil {
		return nil
	}
	return &MediaInfo{
		ID:        v.GetId(),
		Title:     v.GetTitle(),
		MediaType: mediatype.Voice,
		Meta:      cardmeta.Voice(v),
	}
}
