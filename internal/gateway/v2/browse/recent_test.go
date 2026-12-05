package browse

import (
	"context"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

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
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	"github.com/bukahou/geass/gen/media/music/v1/musicv1connect"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ===== fakes: 每个只实现 ListByOrder, 记下收到的排序字段与分页 =====
//
// ⚠️ 嵌入接口占位其余方法: 路由表若意外调到别的 RPC 会 nil panic, ⛔ 不会静默通过。
// 返回的字符串是枚举名 (如 "ORDER_FIELD_RELEASE_DATE") —— 各资源的 OrderField 是不同类型,
// 统一成名字才能用一张表断言。

type gotOrder struct {
	order    string
	page     int32
	pageSize int32
}

type listFakeAnime struct {
	animev1connect.AnimeServiceClient
	got   *gotOrder
	items []*animev1.Anime
}

func (f *listFakeAnime) ListByOrder(_ context.Context, r *connect.Request[animev1.ListByOrderRequest]) (*connect.Response[animev1.ListByOrderResponse], error) {
	*f.got = gotOrder{r.Msg.GetOrderBy().String(), r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&animev1.ListByOrderResponse{Page: &animev1.Page{Items: f.items}}), nil
}

type listFakeDrama struct {
	dramav1connect.DramaServiceClient
	got *gotOrder
}

func (f *listFakeDrama) ListByOrder(_ context.Context, r *connect.Request[dramav1.ListByOrderRequest]) (*connect.Response[dramav1.ListByOrderResponse], error) {
	*f.got = gotOrder{r.Msg.GetOrderBy().String(), r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&dramav1.ListByOrderResponse{}), nil
}

type listFakeMovie struct {
	moviev1connect.MovieServiceClient
	got *gotOrder
}

func (f *listFakeMovie) ListByOrder(_ context.Context, r *connect.Request[moviev1.ListByOrderRequest]) (*connect.Response[moviev1.ListByOrderResponse], error) {
	*f.got = gotOrder{r.Msg.GetOrderBy().String(), r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&moviev1.ListByOrderResponse{}), nil
}

type listFakeAv struct {
	avv1connect.AVServiceClient
	got *gotOrder
}

func (f *listFakeAv) ListByOrder(_ context.Context, r *connect.Request[avv1.ListByOrderRequest]) (*connect.Response[avv1.ListByOrderResponse], error) {
	*f.got = gotOrder{r.Msg.GetOrderBy().String(), r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&avv1.ListByOrderResponse{}), nil
}

type listFakeUra struct {
	uraanimev1connect.UraAnimeServiceClient
	got *gotOrder
}

func (f *listFakeUra) ListByOrder(_ context.Context, r *connect.Request[uraanimev1.ListByOrderRequest]) (*connect.Response[uraanimev1.ListByOrderResponse], error) {
	*f.got = gotOrder{r.Msg.GetOrderBy().String(), r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&uraanimev1.ListByOrderResponse{}), nil
}

type listFakeThreed struct {
	threedv1connect.ThreedServiceClient
	got *gotOrder
}

func (f *listFakeThreed) ListByOrder(_ context.Context, r *connect.Request[threedv1.ListByOrderRequest]) (*connect.Response[threedv1.ListByOrderResponse], error) {
	*f.got = gotOrder{r.Msg.GetOrderBy().String(), r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&threedv1.ListByOrderResponse{}), nil
}

type listFakeClip struct {
	clipv1connect.ClipServiceClient
	got *gotOrder
}

func (f *listFakeClip) ListByOrder(_ context.Context, r *connect.Request[clipv1.ListByOrderRequest]) (*connect.Response[clipv1.ListByOrderResponse], error) {
	*f.got = gotOrder{r.Msg.GetOrderBy().String(), r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&clipv1.ListByOrderResponse{}), nil
}

// listFakeMusic 覆盖专辑与歌曲两条: 专辑的"顺序"记成 ALBUM_BY_ORDER (那个 RPC 没有排序字段,
// 下游固定按发行日), 歌曲记 SongOrder 的名字。
type listFakeMusic struct {
	musicv1connect.MusicServiceClient
	got   *gotOrder
	songs []*musicv1.Song
}

func (f *listFakeMusic) ListAlbumsByOrder(_ context.Context, r *connect.Request[musicv1.ListAlbumsByOrderRequest]) (*connect.Response[musicv1.ListAlbumsByOrderResponse], error) {
	*f.got = gotOrder{"ALBUM_BY_ORDER", r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&musicv1.ListAlbumsByOrderResponse{}), nil
}

func (f *listFakeMusic) ListSongs(_ context.Context, r *connect.Request[musicv1.ListSongsRequest]) (*connect.Response[musicv1.ListSongsResponse], error) {
	*f.got = gotOrder{r.Msg.GetOrder().String(), r.Msg.GetPage(), r.Msg.GetPageSize()}
	return connect.NewResponse(&musicv1.ListSongsResponse{Page: &musicv1.SongPage{Items: f.songs}}), nil
}

// orderHandler 装好全部 fake, 共用一个记录槽 —— 每次只调一类, 槽里就是那一次的请求。
func orderHandler() (*Handler, *gotOrder, *listFakeAnime, *listFakeMusic) {
	got := &gotOrder{}
	anime := &listFakeAnime{got: got}
	music := &listFakeMusic{got: got}
	return &Handler{media: &client.MediaClients{
		Anime:    anime,
		Drama:    &listFakeDrama{got: got},
		Movie:    &listFakeMovie{got: got},
		Av:       &listFakeAv{got: got},
		UraAnime: &listFakeUra{got: got},
		Threed:   &listFakeThreed{got: got},
		Clip:     &listFakeClip{got: got},
		Music:    music,
	}}, got, anime, music
}

func adultCtx() context.Context {
	return shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
}

// ===== 路由表 =====

// ⭐⭐ 每一类、两种顺序, 送给下游的排序字段都要对 —— 这张表就是两个端点的全部语义。
//
// 漏掉一类的症状是客户端点进去拿到 400 (看起来像"这个类型坏了");
// 排序字段配错的症状更糟: 列表照常返回, 只是顺序不对, ⛔ 零报错。
func Test全量翻页_每类两种顺序送给下游的排序字段(t *testing.T) {
	cases := []struct {
		mt       api.MediaType
		added    string
		released string
	}{
		{api.MediaTypeAnime, "ORDER_FIELD_CREATED_AT", "ORDER_FIELD_RELEASE_DATE"},
		{api.MediaTypeDrama, "ORDER_FIELD_CREATED_AT", "ORDER_FIELD_RELEASE_DATE"},
		{api.MediaTypeMovie, "ORDER_FIELD_CREATED_AT", "ORDER_FIELD_RELEASE_DATE"},
		{api.MediaTypeAv, "ORDER_FIELD_CREATED_AT", "ORDER_FIELD_RELEASE_DATE"},
		{api.MediaTypeUraanime, "ORDER_FIELD_CREATED_AT", "ORDER_FIELD_RELEASE_DATE"},
		{api.MediaTypeThreed, "ORDER_FIELD_CREATED_AT", "ORDER_FIELD_RELEASE_DATE"},
		{api.MediaTypeClip, "ORDER_FIELD_CREATED_AT", "ORDER_FIELD_RELEASE_DATE"},
		// album 两种都是发行日 (下游固定), /recent 里的历史例外
		{api.MediaTypeAlbum, "ALBUM_BY_ORDER", "ALBUM_BY_ORDER"},
	}
	h, got, _, _ := orderHandler()
	for _, c := range cases {
		for _, o := range []struct {
			order listOrder
			want  string
		}{{orderAdded, c.added}, {orderReleased, c.released}} {
			*got = gotOrder{}
			if _, err := h.fetchList(adultCtx(), c.mt, o.order, noAlbumGroup, 3, 40); err != nil {
				t.Fatalf("%s/%d: 不该出错: %v", c.mt, o.order, err)
			}
			if got.order != o.want {
				t.Errorf("%s/%d: 下游收到 %q, 期望 %q", c.mt, o.order, got.order, o.want)
			}
			if got.page != 3 || got.pageSize != 40 {
				t.Errorf("%s/%d: 分页没透传, 收到 page=%d size=%d", c.mt, o.order, got.page, got.pageSize)
			}
		}
	}
}

// ⭐ 歌曲只在"最新发布"里 (借专辑发行日, D4c); "最新入库"走 /browse/song, 这里必须 400。
func Test全量翻页_歌曲只支持最新发布(t *testing.T) {
	h, got, _, _ := orderHandler()
	if _, err := h.fetchList(adultCtx(), api.MediaTypeSong, orderReleased, noAlbumGroup, 1, 20); err != nil {
		t.Fatalf("歌曲按发布日不该出错: %v", err)
	}
	if got.order != "SONG_ORDER_RELEASE_DATE" {
		t.Fatalf("歌曲必须请求按发行日排, 实际 %q", got.order)
	}
	*got = gotOrder{}
	_, err := h.fetchList(adultCtx(), api.MediaTypeSong, orderAdded, noAlbumGroup, 1, 20)
	if code(t, err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "/api/v2/browse/song") {
		t.Fatalf("歌曲的最新入库应 400 并指向 /browse/song, 实际 %v", err)
	}
	if got.order != "" {
		t.Fatal("被拒的请求不该打到下游")
	}
}

// ⭐⭐ 音声两种顺序都必须被【明确拒绝】, ⛔ 不能返回空列表 —— 而且理由不同:
// 最新发布: 音声没有发布日 (D4a); 最新入库: 同一类型不该有两种"最新" (2026-09-16)。
// ⚠️ 空列表会让客户端以为"这一类确实没有作品", 而实际是它走错了端点。
func Test全量翻页_音声被拒而不是空列表(t *testing.T) {
	h, got, _, _ := orderHandler()
	for _, o := range []struct {
		order listOrder
		hint  string
	}{{orderReleased, "没有发布日"}, {orderAdded, "系列聚合"}} {
		cards, err := h.fetchList(adultCtx(), api.MediaTypeVoice, o.order, noAlbumGroup, 1, 20)
		if err == nil {
			t.Fatalf("音声/%d 应被拒绝, 实际返回了 %d 条", o.order, len(cards))
		}
		if code(t, err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), o.hint) {
			t.Fatalf("音声/%d: 期望 400 且说明「%s」, 实际 %v", o.order, o.hint, err)
		}
	}
	if got.order != "" {
		t.Fatal("被拒的请求不该打到下游")
	}
	// 阳性对照: 未知类型也必须 400 —— 否则"音声被拒"可能只是整张表都坏了。
	if _, err := h.fetchList(adultCtx(), api.MediaType("nope"), orderReleased, noAlbumGroup, 1, 20); code(t, err) != connect.CodeInvalidArgument {
		t.Fatal("对照失败: 未知类型没有返回 invalid_argument")
	}
}

// ===== 端点 =====

// ⛔ 门禁必须在取数之前 —— media 为 nil 时不 panic 本身就是证据。两个端点都要验。
func Test全量翻页_无权者取成人类型被拒(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background()) // 登录但无 content:adult
	for _, mt := range []api.MediaType{api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip} {
		if _, err := h.ListRecentByType(ctx, api.ListRecentByTypeRequestObject{MediaType: mt}); code(t, err) != connect.CodePermissionDenied {
			t.Fatalf("/recent %s: 期望 permission_denied, 实际 %v", mt, err)
		}
		if _, err := h.ListReleasedByType(ctx, api.ListReleasedByTypeRequestObject{MediaType: mt}); code(t, err) != connect.CodePermissionDenied {
			t.Fatalf("/released %s: 期望 permission_denied, 实际 %v", mt, err)
		}
	}
}

// ⭐ /released 端到端: 走 RELEASE_DATE、卡片带完整发布日 (按 JST)、拿满一页给下一页游标。
func Test最新发布_卡片带发布日且给下一页游标(t *testing.T) {
	jst := time.FixedZone("JST", 9*3600)
	h, got, anime, _ := orderHandler()
	anime.items = []*animev1.Anime{
		// DB 存 JST 当天 00:00 —— 换成 UTC 是前一天 15:00, 按 UTC 格式化会早一天
		{Id: 810068, TitleCn: "从0位居民开始的边境领主大人", ReleaseDate: timestamppb.New(time.Date(2026, 7, 10, 0, 0, 0, 0, jst))},
		{Id: 1, TitleCn: "日期未知的那一部"},
	}
	limit := 2
	resp, err := h.ListReleasedByType(context.Background(), api.ListReleasedByTypeRequestObject{
		MediaType: api.MediaTypeAnime, Params: api.ListReleasedByTypeParams{Limit: &limit},
	})
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	page := resp.(api.ListReleasedByType200JSONResponse)
	if got.order != "ORDER_FIELD_RELEASE_DATE" {
		t.Fatalf("/released 必须请求按发布日排, 实际 %q", got.order)
	}
	if d := page.Items[0].ReleaseDate; d == nil || *d != "2026-07-10" {
		t.Fatalf("发布日应为 JST 的 2026-07-10, 实际 %v", d)
	}
	if page.Items[1].ReleaseDate != nil {
		t.Fatalf("没有发布日时应省略字段, 实际 %q", *page.Items[1].ReleaseDate)
	}
	if page.NextCursor == nil {
		t.Fatal("拿满一页 (2/2) 应给下一页游标")
	}
}

// ⭐ 歌曲卡片的日期借自专辑, 并按精度截断 —— 只知到年的不能印成 1 月 1 日。
func Test最新发布_歌曲日期按专辑精度截断(t *testing.T) {
	h, _, _, music := orderHandler()
	music.songs = []*musicv1.Song{
		{Id: 1, Title: "墨尔本，晴", ReleaseDate: "2006-01-01", DatePrecision: "year"},
		{Id: 2, Title: "揽仙歌", ReleaseDate: "2025-04-14", DatePrecision: "day"},
	}
	cards, err := h.fetchList(adultCtx(), api.MediaTypeSong, orderReleased, noAlbumGroup, 1, 20)
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	if d := cards[0].ReleaseDate; d == nil || *d != "2006" {
		t.Fatalf("只知到年的应给 '2006', 实际 %v", d)
	}
	if d := cards[1].ReleaseDate; d == nil || *d != "2025-04-14" {
		t.Fatalf("精确到日的应原样给, 实际 %v", d)
	}
	if y := cards[0].Year; y == nil || *y != 2006 {
		t.Fatalf("歌曲卡片也应带年份, 实际 %v", y)
	}
}
