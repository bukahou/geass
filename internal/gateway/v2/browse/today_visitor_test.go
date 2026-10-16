package browse

import (
	"context"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// 假 anime 下游: 共 animeTotal 部, 第 page 页 (pageSize=1) 的那一部 id = page ——
// 于是卡片 id 直接暴露了用的是哪个种子。
const animeTotal = 50

type fakeAnimeOrder struct{ animev1connect.AnimeServiceClient }

func (fakeAnimeOrder) ListByOrder(_ context.Context, r *connect.Request[animev1.ListByOrderRequest]) (*connect.Response[animev1.ListByOrderResponse], error) {
	return connect.NewResponse(&animev1.ListByOrderResponse{Page: &animev1.Page{
		Total: animeTotal, Items: []*animev1.Anime{{Id: int64(r.Msg.GetPage()), TitleCn: "a"}},
	}}), nil
}

// 电影 / 剧集为空库: 挑选会跳过它们落到动漫, 让期望值只取决于种子。
type emptyMovie struct{ moviev1connect.MovieServiceClient }

func (emptyMovie) ListByOrder(context.Context, *connect.Request[moviev1.ListByOrderRequest]) (*connect.Response[moviev1.ListByOrderResponse], error) {
	return connect.NewResponse(&moviev1.ListByOrderResponse{Page: &moviev1.Page{}}), nil
}

type emptyDrama struct{ dramav1connect.DramaServiceClient }

func (emptyDrama) ListByOrder(context.Context, *connect.Request[dramav1.ListByOrderRequest]) (*connect.Response[dramav1.ListByOrderResponse], error) {
	return connect.NewResponse(&dramav1.ListByOrderResponse{Page: &dramav1.Page{}}), nil
}

func todayHandler() *Handler {
	return &Handler{media: &client.MediaClients{
		Anime: fakeAnimeOrder{}, Movie: emptyMovie{}, Drama: emptyDrama{},
		Music: &fakeMusicClient{page: &musicv1.AlbumPage{Total: 122, Items: []*musicv1.Album{{Id: 863, Title: "揽仙歌"}}}},
	}}
}

func withUser(id string) context.Context {
	h := http.Header{}
	h.Set("X-User-Id", id)
	return client.WithForwardedMetadata(context.Background(), h)
}

var todayAt = time.Date(2026, 10, 11, 3, 0, 0, 0, time.UTC)

func wantAnimeID(seed uint64) int64 { return int64(seed%animeTotal) + 1 }

// ⭐ 访客 (2026-10-11 起 /browse/today 免登录): 不报错、不返回空, 按【日期】挑 ——
// 全站访客同一天同一部。
func Test今天_访客按日期挑选(t *testing.T) {
	h := todayHandler()
	got, ok := h.todayPick(context.Background(), todayAt)
	if !ok || got.Video == nil || got.Album == nil {
		t.Fatalf("访客也应拿到两格, 实际 ok=%v %+v", ok, got)
	}
	if want := wantAnimeID(todaySeed("", todayAt)); got.Video.MediaId != want {
		t.Fatalf("访客应按日期种子挑到 #%d, 实际 #%d", want, got.Video.MediaId)
	}
	again, _ := h.todayPick(context.Background(), todayAt.Add(5*time.Hour))
	if again.Video.MediaId != got.Video.MediaId {
		t.Fatal("同一天 (JST) 的访客应永远是同一部")
	}
}

// ⭐ 登录用户的种子【不变】: 仍是用户 id + 日期 —— 搬家不能让登录用户的「今天」跳一次。
// 阴性对照: 选一个与访客种子落点不同的用户, 证明这条断言确实区分得开两种种子。
func Test今天_登录用户仍按人打散(t *testing.T) {
	const uid = "00000000-0000-0000-0000-000000000001"
	if wantAnimeID(todaySeed(uid, todayAt)) == wantAnimeID(todaySeed("", todayAt)) {
		t.Fatal("对照失败: 该用户与访客恰好落在同一部, 换一个用户 id 再测")
	}
	got, ok := todayHandler().todayPick(withUser(uid), todayAt)
	if !ok || got.Video == nil {
		t.Fatalf("登录用户应拿到影视格, 实际 %+v", got)
	}
	if want := wantAnimeID(todaySeed(uid, todayAt)); got.Video.MediaId != want {
		t.Fatalf("登录用户应按 用户id+日期 挑到 #%d, 实际 #%d", want, got.Video.MediaId)
	}
	// 种子串与旧实现逐字一致 (旧: hashOf(userID + "|" + date)) —— 变了所有人的「今天」都会跳。
	if todaySeed(uid, todayAt) != hashOf(uid+"|2026-10-11") {
		t.Fatal("登录用户的种子串变了, 与 /me/today 旧实现不再一致")
	}
}

// ⭐ 新旧两条路径必须给出【同一结果】: 客户端从 /me/today 切到 /browse/today 时「今天那部」不能变。
func Test今天_新旧路径结果相同(t *testing.T) {
	h := todayHandler()
	ctx := withUser("u-42")
	nr, err := h.GetToday(ctx, api.GetTodayRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	or, err := h.GetTodayPick(ctx, api.GetTodayPickRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	n, ok1 := nr.(api.GetToday200JSONResponse)
	o, ok2 := or.(api.GetTodayPick200JSONResponse)
	if !ok1 || !ok2 {
		t.Fatalf("两条路径都应 200, 实际 %T / %T", nr, or)
	}
	if n.Video.MediaId != o.Video.MediaId || n.Album.MediaId != o.Album.MediaId {
		t.Fatalf("新旧路径结果不同: 新 %d/%d 旧 %d/%d", n.Video.MediaId, n.Album.MediaId, o.Video.MediaId, o.Album.MediaId)
	}
}
