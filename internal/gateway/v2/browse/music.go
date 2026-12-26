package browse

import (
	"context"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// music.go —— 音乐 (专辑 / 歌曲) 的 v2 端点, 读【新表】music_*。
//
// ⭐ 为什么首页要随机: 音乐库是【静态】的 —— 不导入新歌时, 穷举清单每次打开一模一样。
// 用户 2026-09-16 据此否掉了"全部歌曲平铺"的首页, 改成按日期与随机组织。
// ⇒ 随机从锦上添花变成了第一位的能力。
//
// ⚠️ 随机在服务端算。⛔ 客户端不该把全库拉下来自己挑 (那是把业务规则搬到端上)。

// RandomAlbums GET /api/v2/browse/album/random — 随机专辑, 可按分类。
func (h *Handler) RandomAlbums(ctx context.Context, req api.RandomAlbumsRequestObject) (api.RandomAlbumsResponseObject, error) {
	p := req.Params
	category := ""
	if p.Category != nil {
		category = *p.Category
	}
	r, err := h.media.Music.RandomAlbums(ctx, client.NewMediaRequest(ctx, &musicv1.RandomAlbumsRequest{
		Limit: int32(shared.ResolveLimit(p.Limit)), Category: category}))
	if err != nil {
		return nil, err
	}
	// ⛔ 随机结果没有"下一页"—— 再来一次就是另一批, 游标没有意义。
	return api.RandomAlbums200JSONResponse(api.MediaCardPage{
		Items: shared.CardsFromMusicAlbum(r.Msg.GetItems()),
	}), nil
}

// ListAlbumArtists GET /api/v2/browse/album/artists —— 歌手目录。
//
// ⭐ 聚合在下游 (music.ListArtists), 网关只做形状翻译; 排序与口径 (只算主歌手) 都是下游定的。
func (h *Handler) ListAlbumArtists(ctx context.Context, req api.ListAlbumArtistsRequestObject) (api.ListAlbumArtistsResponseObject, error) {
	// 契约: 默认 50, 最大 200
	limit := shared.ClampLimit(req.Params.Limit, 50, 200)
	r, err := h.media.Music.ListArtists(ctx, client.NewMediaRequest(ctx, &musicv1.ListArtistsRequest{Limit: limit, Name: textOf(req.Params.Name)}))
	if err != nil {
		return nil, err
	}
	items := make([]api.ArtistSummary, 0, len(r.Msg.GetItems()))
	for _, a := range r.Msg.GetItems() {
		items = append(items, api.ArtistSummary{
			Name: a.GetName(), AlbumCount: int(a.GetAlbumCount()), CoverUrl: a.GetCoverUrl(),
			// 0 / 空串 = 下游不知道 (或没有), 契约约定省略
			SongCount: shared.OptInt(a.GetSongCount()),
			FirstYear: shared.OptInt(a.GetFirstYear()), LastYear: shared.OptInt(a.GetLastYear()),
			Country: shared.OptStr(a.GetCountry()),
		})
	}
	return api.ListAlbumArtists200JSONResponse(api.ArtistList{Items: items}), nil
}

// textOf 可选的文字参数: 没给 = 空串。
func textOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// GetSongLyrics GET /api/v2/browse/song/{id}/lyrics —— 播放时按需取一首歌的歌词。
//
// ⭐ 列表刻意不带歌词 (大字段), 见契约说明; 下游 GetSong 本来就带全量歌词, 网关只做形状翻译。
// ⚠️ 下游 lyrics_format 可能是空串 (老数据): 有歌词按 plain, 没歌词按 none —— 客户端永远拿到三值之一。
func (h *Handler) GetSongLyrics(ctx context.Context, req api.GetSongLyricsRequestObject) (api.GetSongLyricsResponseObject, error) {
	r, err := h.media.Music.GetSong(ctx, client.NewMediaRequest(ctx, &musicv1.GetSongRequest{Id: req.Id}))
	if err != nil {
		return nil, err
	}
	s := r.Msg.GetSong()
	return api.GetSongLyrics200JSONResponse(api.SongLyrics{Format: lyricsFormat(s.GetLyricsFormat(), s.GetLyrics()), Lyrics: s.GetLyrics()}), nil
}

func lyricsFormat(format, lyrics string) api.LyricsFormat {
	switch {
	case lyrics == "":
		return api.LyricsFormatNone
	case format == "lrc":
		return api.LyricsFormatLrc
	default:
		return api.LyricsFormatPlain
	}
}

// RandomSongs GET /api/v2/browse/song/random — 随机歌曲, 直接成播放队列。
//
// ⭐ 每张卡带 streamUrl, 一次请求就能开播 (用户 2026-09-16 裁定),
// ⛔ 不让客户端为每首歌再打一次详情 —— 随机 12 首就是 12 次往返。
func (h *Handler) RandomSongs(ctx context.Context, req api.RandomSongsRequestObject) (api.RandomSongsResponseObject, error) {
	r, err := h.media.Music.RandomSongs(ctx, client.NewMediaRequest(ctx, &musicv1.RandomSongsRequest{
		Limit: int32(shared.ResolveLimit(req.Params.Limit))}))
	if err != nil {
		return nil, err
	}
	return api.RandomSongs200JSONResponse(api.MediaCardPage{
		Items: shared.CardsFromMusicSong(r.Msg.GetItems()),
	}), nil
}

// ListSongs GET /api/v2/browse/song — 全部歌曲, 游标分页; 带 artist 时只要这位歌手【作为主歌手】的歌。
//
// ⭐ 【按歌去重】在下游天然成立: music_song 一首歌一行, 挂几张专辑由关联表表达。
// 出处在卡片的 albums 字段里给全 —— ⛔ 去重与出处都是业务规则, 不放客户端。
// ⭐ 按歌手筛走下游 ListSongsByArtist: 按主歌手本名精确匹配, 与歌手目录的 songCount 同一组行。
func (h *Handler) ListSongs(ctx context.Context, req api.ListSongsRequestObject) (api.ListSongsResponseObject, error) {
	p := req.Params
	page, size := shared.PageParams(p.Limit, p.Cursor)
	songs, err := h.fetchSongs(ctx, p.Artist, page, size)
	if err != nil {
		return nil, err
	}
	cards := shared.CardsFromMusicSong(songs)
	return api.ListSongs200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextCursor(p.Limit, p.Cursor, len(cards))),
	}), nil
}

// fetchSongs 取一页歌曲: artist 为 nil 时全部 (按 id 倒序), 否则只要这位主歌手的。
//
// ⚠️ 契约要求 artist 至少 1 个字符; 空串报 400 —— ⛔ 不当成「没带」(那会返回全部歌曲, 客户端以为是筛过的)。
func (h *Handler) fetchSongs(ctx context.Context, artist *string, page, size int32) ([]*musicv1.Song, error) {
	if artist == nil {
		r, err := h.media.Music.ListSongs(ctx, client.NewMediaRequest(ctx, &musicv1.ListSongsRequest{
			Page: page, PageSize: size}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetPage().GetItems(), nil
	}
	if *artist == "" {
		return nil, shared.BadRequest("artist 不能为空; 不按歌手筛时不要带这个参数")
	}
	r, err := h.media.Music.ListSongsByArtist(ctx, client.NewMediaRequest(ctx, &musicv1.ListSongsByArtistRequest{
		Artist: *artist, Page: page, PageSize: size}))
	if err != nil {
		return nil, err
	}
	return r.Msg.GetPage().GetItems(), nil
}
