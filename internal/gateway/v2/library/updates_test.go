package library

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// 假 library: 只实现 ListFollowUpdates, 原样吐出给定的更新。
type fakeUpdatesLib struct {
	libraryv1connect.LibraryServiceClient
	items []*libraryv1.FollowUpdate
}

func (f fakeUpdatesLib) ListFollowUpdates(context.Context, *connect.Request[libraryv1.ListFollowUpdatesRequest]) (*connect.Response[libraryv1.ListFollowUpdatesResponse], error) {
	return connect.NewResponse(&libraryv1.ListFollowUpdatesResponse{Items: f.items}), nil
}

// 假 media: 按 id 返回固定标题 —— 动漫与剧集用【同一个编号】, 标题不同。
type fakeAnimeByIDs struct {
	animev1connect.AnimeServiceClient
}

func (fakeAnimeByIDs) ListByIDs(_ context.Context, r *connect.Request[animev1.ListByIDsRequest]) (*connect.Response[animev1.ListByIDsResponse], error) {
	out := []*animev1.Anime{}
	for _, id := range r.Msg.GetIds() {
		out = append(out, &animev1.Anime{Id: id, TitleCn: "动漫三号"})
	}
	return connect.NewResponse(&animev1.ListByIDsResponse{Items: out}), nil
}

type fakeDramaByIDs struct {
	dramav1connect.DramaServiceClient
}

func (fakeDramaByIDs) ListByIDs(_ context.Context, r *connect.Request[dramav1.ListByIDsRequest]) (*connect.Response[dramav1.ListByIDsResponse], error) {
	out := []*dramav1.Drama{}
	for _, id := range r.Msg.GetIds() {
		out = append(out, &dramav1.Drama{Id: id, TitleCn: "剧集三号"})
	}
	return connect.NewResponse(&dramav1.ListByIDsResponse{Items: out}), nil
}

// ⭐ 追了动漫 3 号与剧集 3 号、两部都有更新 ⇒ 两条更新各配【自己】的卡片。
//
// 修复前 (2026-10-20): 卡片按编号单键建索引, 后写入的覆盖先写入的,
// 两条更新显示成同一部作品, 点进去是另一部。库里多个类型都有 1 号作品, 不是理论问题。
func Test更新_同号不同类型各配各的卡(t *testing.T) {
	h := NewHandler(
		fakeUpdatesLib{items: []*libraryv1.FollowUpdate{
			{Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: 3}, LatestEpisode: 5, NewEpisodes: 1},
			{Media: &libraryv1.MediaRef{MediaType: "drama", MediaId: 3}, LatestEpisode: 9, NewEpisodes: 2},
		}},
		&client.MediaClients{Anime: fakeAnimeByIDs{}, Drama: fakeDramaByIDs{}},
	)
	resp, err := h.ListUpdates(context.Background(), api.ListUpdatesRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	items := resp.(api.ListUpdates200JSONResponse).Items
	if len(items) != 2 {
		t.Fatalf("应有 2 条更新, 实际 %d 条", len(items))
	}
	want := []struct {
		typ   api.MediaType
		title string
		newEp int
	}{{api.MediaTypeAnime, "动漫三号", 1}, {api.MediaTypeDrama, "剧集三号", 2}}
	for i, w := range want {
		got := items[i]
		if got.Card.MediaType != w.typ || got.Card.Title != w.title || got.NewEpisodes != w.newEp {
			t.Errorf("第 %d 条配错了卡: %s/%q (新 %d 集), 期望 %s/%q (新 %d 集)",
				i+1, got.Card.MediaType, got.Card.Title, got.NewEpisodes, w.typ, w.title, w.newEp)
		}
	}
}

// library 标了 watched_unknown 的条目对外带 watchedUnknown=true; 没标的不带 (对照)。
func Test更新_已看集数未知原样带出(t *testing.T) {
	h := NewHandler(
		fakeUpdatesLib{items: []*libraryv1.FollowUpdate{
			{Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: 3}, LatestEpisode: 5, NewEpisodes: 1},
			{Media: &libraryv1.MediaRef{MediaType: "drama", MediaId: 3}, LatestEpisode: 9, NewEpisodes: 9, WatchedUnknown: true},
		}},
		&client.MediaClients{Anime: fakeAnimeByIDs{}, Drama: fakeDramaByIDs{}},
	)
	resp, err := h.ListUpdates(context.Background(), api.ListUpdatesRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	items := resp.(api.ListUpdates200JSONResponse).Items
	if len(items) != 2 {
		t.Fatalf("应有 2 条更新, 实际 %d 条", len(items))
	}
	if items[0].WatchedUnknown != nil {
		t.Fatalf("已知的条目不该带 watchedUnknown, 实际 %v", *items[0].WatchedUnknown)
	}
	if items[1].WatchedUnknown == nil || !*items[1].WatchedUnknown {
		t.Fatalf("未知的条目应带 watchedUnknown=true, 实际 %+v", items[1])
	}
}
