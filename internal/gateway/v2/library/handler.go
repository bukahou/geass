// Package library 是 API v2 追番与片单端点的 BFF 层。
//
// ⭐ 纯扇出与拼装, ⛔ 无任何业务规则 —— "什么算更新"、"内置片单不可改"、
// "哪些类型可追" 全在 library 服务里。网关再判一次只会多出一个可能与下游
// 不一致的地方。
//
// ⚠️ 本包唯一做的"加工"是把 library 返回的作品坐标换成 MediaCard ——
// library 不认识 media 的字段 (标题、封面), 那是网关的活。
package library

import (
	"context"
	"sync"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"github.com/bukahou/geass/internal/mediatype"
)

// Handler 实现 v2 StrictServerInterface 的追番/片单子集。
type Handler struct {
	lib   libraryv1connect.LibraryServiceClient
	media *client.MediaClients
}

// NewHandler 构造 BFF handler。
func NewHandler(lib libraryv1connect.LibraryServiceClient, media *client.MediaClients) *Handler {
	return &Handler{lib: lib, media: media}
}

// cardsByRef 把一批作品坐标换成卡片, 保持【输入顺序】。
//
// ⚠️ 按类型分组后并发批量取, ⛔ 不为每个坐标各打一次 ——
// 一个片单几十项就是几十次往返。
// ⚠️ 取不到的坐标【跳过】: 作品被删了而片单里还留着引用是正常的,
// ⛔ 不能让整个片单打不开。但一张都补不出、且有类是取失败的 → 返回那次失败:
// 「里面有东西, 只是没取到」⛔ 不答成空列表 (见 shared.Failures); 只补不出一部分时 missing 说明缺几部。
func (h *Handler) cardsByRef(ctx context.Context, refs []*libraryv1.MediaRef) (cards []api.MediaCard, missing *[]api.MissingPart, err error) {
	if len(refs) == 0 {
		return []api.MediaCard{}, nil, nil
	}
	var fails shared.Failures
	idx := h.indexCards(ctx, refs, &fails)
	out := make([]api.MediaCard, 0, len(refs))
	for _, r := range refs {
		if c, ok := idx.find(r); ok {
			out = append(out, c)
		}
	}
	if err := fails.ErrIfEmpty(len(out)); err != nil {
		return nil, nil, err
	}
	return out, fails.Missing(), nil
}

// cardIndex 按【类型 + 编号】索引补好的卡片 —— 给"每个坐标要配回自己那张卡"的调用方用。
//
// ⚠️ 编号只在【同一类型内】唯一: 动漫 3 号与剧集 3 号是两部作品 (库里多个类型都有 1 号)。
// ⛔ 不要把卡片按 MediaId 单键建索引 —— /me/updates 曾经这样做, 追了两部同号作品时
// 两条更新显示成同一张卡 (2026-10-20 修)。
type cardIndex map[string]map[int64]api.MediaCard

func (idx cardIndex) find(r *libraryv1.MediaRef) (api.MediaCard, bool) {
	c, ok := idx[r.GetMediaType()][r.GetMediaId()]
	return c, ok
}

// indexCards 按类型分组并发批量取卡片, 建成 cardIndex。某一类取失败 = 这一类没有卡片, 记进 fails。
func (h *Handler) indexCards(ctx context.Context, refs []*libraryv1.MediaRef, fails *shared.Failures) cardIndex {
	byType := map[string][]int64{}
	for _, r := range refs {
		byType[r.GetMediaType()] = append(byType[r.GetMediaType()], r.GetMediaId())
	}

	var mu sync.Mutex
	found := cardIndex{}
	var wg sync.WaitGroup
	for mt, ids := range byType {
		wg.Add(1)
		go func(mt string, ids []int64) {
			defer wg.Done()
			cards, err := h.fetchCards(ctx, mt, ids)
			if err != nil {
				fails.AddItems(ctx, "library.cards", shared.ContractMediaType(mt), len(ids), err)
				return
			}
			if len(cards) == 0 {
				return
			}
			mu.Lock()
			found[mt] = cards
			mu.Unlock()
		}(mt, ids)
	}
	wg.Wait()
	return found
}

// fetchCards 是"下游写法 → ListByIDs"的静态路由表。
//
// ⚠️ 与 by-facet / detail 同一个判据: mediaType 决定的是"查哪张表",
// 每个值对应一条固定的 RPC, 表里没有 if。
func (h *Handler) fetchCards(ctx context.Context, downType string, ids []int64) (map[int64]api.MediaCard, error) {
	m := h.media
	out := map[int64]api.MediaCard{}
	put := func(cards []api.MediaCard) map[int64]api.MediaCard {
		for _, c := range cards {
			out[c.MediaId] = c
		}
		return out
	}
	//mediatype:except song -- 片单不收歌曲
	switch downType {
	case mediatype.Anime:
		r, err := m.Anime.ListByIDs(ctx, client.NewMediaRequest(ctx, &animev1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromAnime(r.Msg.GetItems())), nil
	case mediatype.Drama:
		r, err := m.Drama.ListByIDs(ctx, client.NewMediaRequest(ctx, &dramav1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromDrama(r.Msg.GetItems())), nil
	case mediatype.Movie:
		r, err := m.Movie.ListByIDs(ctx, client.NewMediaRequest(ctx, &moviev1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromMovie(r.Msg.GetItems())), nil
	case mediatype.AV:
		r, err := m.Av.ListByIDs(ctx, client.NewMediaRequest(ctx, &avv1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromAV(r.Msg.GetItems())), nil
	case mediatype.UraAnime:
		r, err := m.UraAnime.ListByIDs(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromUraAnime(r.Msg.GetItems())), nil
	case mediatype.Threed:
		r, err := m.Threed.ListByIDs(ctx, client.NewMediaRequest(ctx, &threedv1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromThreed(r.Msg.GetItems())), nil
	case mediatype.Clip:
		r, err := m.Clip.ListByIDs(ctx, client.NewMediaRequest(ctx, &clipv1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromClip(r.Msg.GetItems())), nil
	case mediatype.Voice:
		r, err := m.Voice.ListByIDs(ctx, client.NewMediaRequest(ctx, &voicev1.ListByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromVoice(r.Msg.GetItems())), nil
	case mediatype.Album:
		// ⭐ 2026-09-16 补上: 新表有 ListAlbumsByIDs 了, 片单里的专辑不再是空缺。
		r, err := m.Music.ListAlbumsByIDs(ctx, client.NewMediaRequest(ctx, &musicv1.ListAlbumsByIDsRequest{Ids: ids}))
		if err != nil {
			return nil, err
		}
		return put(shared.CardsFromMusicAlbum(r.Msg.GetItems())), nil
	}
	// ⚠️ song 不进片单: 下游 collection_items 的 media_type 白名单里没有它。
	// ⛔ 不编一张空卡 —— 客户端点进去会拿到 404。
	return nil, nil
}
