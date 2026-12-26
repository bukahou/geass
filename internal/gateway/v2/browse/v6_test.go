package browse

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	"github.com/bukahou/geass/gen/media/music/v1/musicv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// ===== /rated =====

// ⭐ 三类都请求 RATING, 分页透传; 拿满一页给下一页游标 (与 /released 同一套 listPage)。
func Test按评分_三类都请求评分排序且翻页(t *testing.T) {
	h, got, anime, _ := orderHandler()
	anime.items = []*animev1.Anime{{Id: 1, TitleCn: "甲"}, {Id: 2, TitleCn: "乙"}}
	limit := 2
	resp, err := h.ListRatedByType(context.Background(), api.ListRatedByTypeRequestObject{
		MediaType: api.MediaTypeAnime, Params: api.ListRatedByTypeParams{Limit: &limit}})
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	if got.order != "ORDER_FIELD_RATING" || got.page != 1 || got.pageSize != 2 {
		t.Fatalf("anime 应请求 RATING 第 1 页 2 条, 实际 %+v", *got)
	}
	page := resp.(api.ListRatedByType200JSONResponse)
	if page.NextCursor == nil {
		t.Fatal("拿满一页应给下一页游标")
	}
	// 第二页: 游标原样带回 → 下游 page=2
	resp2, err := h.ListRatedByType(context.Background(), api.ListRatedByTypeRequestObject{
		MediaType: api.MediaTypeAnime, Params: api.ListRatedByTypeParams{Limit: &limit, Cursor: page.NextCursor}})
	if err != nil || got.page != 2 {
		t.Fatalf("第二页应请求 page=2, 实际 %+v err=%v", *got, err)
	}
	_ = resp2
	for _, mt := range []api.MediaType{api.MediaTypeMovie, api.MediaTypeDrama} {
		*got = gotOrder{}
		if _, err := h.ListRatedByType(context.Background(), api.ListRatedByTypeRequestObject{MediaType: mt}); err != nil {
			t.Fatalf("%s 不该出错: %v", mt, err)
		}
		if got.order != "ORDER_FIELD_RATING" {
			t.Fatalf("%s 应请求 RATING, 实际 %q", mt, got.order)
		}
	}
}

// ===== albumGroup =====

type groupFakeMusic struct {
	musicv1connect.MusicServiceClient
	byOrder, byArtist musicv1.AlbumGroup
	calls             int
}

func (f *groupFakeMusic) ListAlbumsByOrder(_ context.Context, r *connect.Request[musicv1.ListAlbumsByOrderRequest]) (*connect.Response[musicv1.ListAlbumsByOrderResponse], error) {
	f.calls++
	f.byOrder = r.Msg.GetGroup()
	return connect.NewResponse(&musicv1.ListAlbumsByOrderResponse{}), nil
}

func (f *groupFakeMusic) ListAlbumsByArtist(_ context.Context, r *connect.Request[musicv1.ListAlbumsByArtistRequest]) (*connect.Response[musicv1.ListAlbumsByArtistResponse], error) {
	f.calls++
	f.byArtist = r.Msg.GetGroup()
	return connect.NewResponse(&musicv1.ListAlbumsByArtistResponse{}), nil
}

// ⭐ 分组送到下游 (服务端分组、各自分页); 不带时是「不分组」。
func Test专辑分组_送到下游(t *testing.T) {
	music := &groupFakeMusic{}
	h := &Handler{media: &client.MediaClients{Music: music}}
	singles := api.ListRecentByTypeParamsAlbumGroupSingles
	if _, err := h.ListRecentByType(context.Background(), api.ListRecentByTypeRequestObject{
		MediaType: api.MediaTypeAlbum, Params: api.ListRecentByTypeParams{AlbumGroup: &singles}}); err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	if music.byOrder != musicv1.AlbumGroup_ALBUM_GROUP_SINGLES {
		t.Fatalf("/recent 应把 singles 送到下游, 实际 %s", music.byOrder)
	}
	albums := api.BrowseByFacetParamsAlbumGroupAlbums
	if _, err := h.BrowseByFacet(context.Background(), api.BrowseByFacetRequestObject{Params: api.BrowseByFacetParams{
		MediaType: api.MediaTypeAlbum, Field: api.FacetFieldArtist, Value: "许嵩", AlbumGroup: &albums}}); err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	if music.byArtist != musicv1.AlbumGroup_ALBUM_GROUP_ALBUMS {
		t.Fatalf("by-facet 应把 albums 送到下游, 实际 %s", music.byArtist)
	}
	// 阴性对照: 不带参数 = 不分组
	if _, err := h.ListRecentByType(context.Background(), api.ListRecentByTypeRequestObject{MediaType: api.MediaTypeAlbum}); err != nil {
		t.Fatal(err)
	}
	if music.byOrder != musicv1.AlbumGroup_ALBUM_GROUP_UNSPECIFIED {
		t.Fatalf("不带 albumGroup 应不分组, 实际 %s", music.byOrder)
	}
}

// ⛔ 非专辑、专辑按分类、不认识的取值 —— 一律 400 且不打下游 (静默忽略会让客户端以为分过组)。
func Test专辑分组_用错地方400(t *testing.T) {
	music := &groupFakeMusic{}
	h := &Handler{media: &client.MediaClients{Music: music}}
	singles := api.BrowseByFacetParamsAlbumGroupSingles
	bad := api.BrowseByFacetParamsAlbumGroup("eps")
	cases := map[string]api.BrowseByFacetParams{
		"动画带分组":    {MediaType: api.MediaTypeAnime, Field: api.FacetFieldStudio, Value: "x", AlbumGroup: &singles},
		"专辑按分类带分组": {MediaType: api.MediaTypeAlbum, Field: api.FacetFieldCategory, Value: "流行", AlbumGroup: &singles},
		"不认识的取值":   {MediaType: api.MediaTypeAlbum, Field: api.FacetFieldArtist, Value: "许嵩", AlbumGroup: &bad},
	}
	for name, p := range cases {
		if _, err := h.BrowseByFacet(context.Background(), api.BrowseByFacetRequestObject{Params: p}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}
	recentSingles := api.ListRecentByTypeParamsAlbumGroupSingles
	if _, err := h.ListRecentByType(context.Background(), api.ListRecentByTypeRequestObject{
		MediaType: api.MediaTypeMovie, Params: api.ListRecentByTypeParams{AlbumGroup: &recentSingles}}); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("/recent 电影带分组应 400, 实际 %v", err)
	}
	if music.calls != 0 {
		t.Fatalf("被拒的请求不该打到下游, 实际 %d 次", music.calls)
	}
}

// ===== /spotlight =====

func strp(s string) *string { return &s }

// ⭐ 只从有图的里挑: movie / drama 要横版剧照, anime 有封面即可; 同一天同一部, 一部都没有时 ok=false。
func Test代表作_只挑有图的且同一天不变(t *testing.T) {
	day := time.Date(2026, 12, 3, 23, 0, 0, 0, time.UTC) // JST 已是 12-04
	movies := []api.MediaCard{
		{MediaType: api.MediaTypeMovie, MediaId: 1, CoverUrl: "c1"},                          // 没有横版剧照 → 不要
		{MediaType: api.MediaTypeMovie, MediaId: 2, CoverUrl: "c2", BackdropUrl: strp("b2")}, // 合格
		{MediaType: api.MediaTypeMovie, MediaId: 3, CoverUrl: "c3", BackdropUrl: strp("b3")}, // 合格
	}
	first, ok := pickSpotlight(api.MediaTypeMovie, movies, day)
	if !ok || first.MediaId == 1 {
		t.Fatalf("应挑一部有横版剧照的, 实际 %+v ok=%v", first, ok)
	}
	for i := 0; i < 5; i++ {
		again, _ := pickSpotlight(api.MediaTypeMovie, movies, day.Add(time.Duration(i)*time.Minute))
		if again.MediaId != first.MediaId {
			t.Fatalf("同一天应是同一部, 先 %d 后 %d", first.MediaId, again.MediaId)
		}
	}
	if _, ok := pickSpotlight(api.MediaTypeMovie, movies[:1], day); ok {
		t.Fatal("一部合格的都没有时应 ok=false (端点据此 404)")
	}
	anime := []api.MediaCard{{MediaType: api.MediaTypeAnime, MediaId: 9, CoverUrl: "c9"}}
	if got, ok := pickSpotlight(api.MediaTypeAnime, anime, day); !ok || got.MediaId != 9 {
		t.Fatalf("动画有封面即可, 实际 %+v ok=%v", got, ok)
	}
}

// ⭐ 种子按 JST 日期换、按类型分开; ⛔ 不掺用户 id (同一天所有人同一部)。
func Test代表作_种子按JST日期与类型(t *testing.T) {
	jst := time.FixedZone("JST", 9*3600)
	a := spotlightSeed(api.MediaTypeMovie, time.Date(2026, 12, 3, 0, 30, 0, 0, jst))
	b := spotlightSeed(api.MediaTypeMovie, time.Date(2026, 12, 3, 23, 30, 0, 0, jst))
	c := spotlightSeed(api.MediaTypeMovie, time.Date(2026, 12, 4, 0, 30, 0, 0, jst))
	if a != b || a == c {
		t.Fatal("同一个 JST 日应同种子, 换一天应换种子")
	}
	if a == spotlightSeed(api.MediaTypeAnime, time.Date(2026, 12, 3, 0, 30, 0, 0, jst)) {
		t.Fatal("不同类型应各自一个种子")
	}
}

type spotFakeMovie struct {
	moviev1connect.MovieServiceClient
	got   *moviev1.ListByOrderRequest
	items []*moviev1.Movie
}

func (f *spotFakeMovie) ListByOrder(_ context.Context, r *connect.Request[moviev1.ListByOrderRequest]) (*connect.Response[moviev1.ListByOrderResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&moviev1.ListByOrderResponse{Page: &moviev1.Page{Items: f.items}}), nil
}

// 端点: 候选取评分前 12 部; 都没有横版剧照时 404。
func Test代表作_端点取评分前12且无合格时404(t *testing.T) {
	fake := &spotFakeMovie{items: []*moviev1.Movie{{Id: 1, TitleCn: "无剧照", CoverUrl: "c"}}}
	h := &Handler{media: &client.MediaClients{Movie: fake}}
	_, err := h.GetSpotlight(context.Background(), api.GetSpotlightRequestObject{MediaType: api.MediaTypeMovie})
	if code(t, err) != connect.CodeNotFound {
		t.Fatalf("没有合格的应 404, 实际 %v", err)
	}
	if fake.got.GetOrderBy() != moviev1.OrderField_ORDER_FIELD_RATING || fake.got.GetPage() != 1 || fake.got.GetPageSize() != spotlightPool {
		t.Fatalf("候选应是评分前 %d 部, 实际 %+v", spotlightPool, fake.got)
	}
	fake.items = append(fake.items, &moviev1.Movie{Id: 2, TitleCn: "有剧照", CoverUrl: "c", BackdropUrl: "b"})
	resp, err := h.GetSpotlight(context.Background(), api.GetSpotlightRequestObject{MediaType: api.MediaTypeMovie})
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	if card := resp.(spotlightResponse); card.MediaId != 2 || card.BackdropUrl == nil || card.StillUrls != nil {
		t.Fatalf("应挑有剧照的那部且卡片带 backdropUrl (电影不带 stillUrls), 实际 %+v", card)
	}
}

// ===== 年份柱图的取数 与 /top-facets =====

type statsFakeAnime struct {
	animev1connect.AnimeServiceClient
	gotLimit int32
}

func (f *statsFakeAnime) ListReleaseYearCounts(context.Context, *connect.Request[animev1.ListReleaseYearCountsRequest]) (*connect.Response[animev1.ListReleaseYearCountsResponse], error) {
	return connect.NewResponse(&animev1.ListReleaseYearCountsResponse{Items: []*animev1.YearCount{{Year: 2006, Count: 1}, {Year: 2023, Count: 12}}}), nil
}

func (f *statsFakeAnime) ListTopStudios(_ context.Context, r *connect.Request[animev1.ListTopStudiosRequest]) (*connect.Response[animev1.ListTopStudiosResponse], error) {
	f.gotLimit = r.Msg.GetLimit()
	return connect.NewResponse(&animev1.ListTopStudiosResponse{Items: []*animev1.StudioCount{
		{Studio: "A-1 Pictures", Count: 6, ImageUrl: "https://cdn/a.jpg"},
		{Studio: "Madhouse", Count: 6}, // 没有图 → 省略
	}}), nil
}

func Test年份与排名_形状翻译与limit(t *testing.T) {
	fake := &statsFakeAnime{}
	h := &Handler{media: &client.MediaClients{Anime: fake}}
	items, err := h.fetchYearCounts(context.Background(), api.MediaTypeAnime)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[1] != (releaseYearCount{Year: 2023, Count: 12}) {
		t.Fatalf("年份应原样翻译, 实际 %+v", items)
	}
	for in, want := range map[int]int32{0: 8, -1: 8, 5: 5, 200: 200, 1000: 200} {
		in := in
		limit := &in
		resp, err := h.ListTopFacetValues(context.Background(), api.ListTopFacetValuesRequestObject{
			MediaType: api.MediaTypeAnime, Params: api.ListTopFacetValuesParams{Field: api.FacetFieldStudio, Limit: limit}})
		if err != nil {
			t.Fatal(err)
		}
		// 下游多取一个 (判断有没有下一页), 见 ListTopFacetValues
		if fake.gotLimit != want+1 {
			t.Errorf("limit=%d 应送 %d+1, 实际 %d", in, want, fake.gotLimit)
		}
		items := resp.(api.ListTopFacetValues200JSONResponse).Items
		if items[0].Value != "A-1 Pictures" || items[0].ImageUrl == nil || items[1].ImageUrl != nil {
			t.Fatalf("取值 / 配图翻译不对 (没有图应省略), 实际 %+v", items)
		}
	}
	if _, err := h.ListTopFacetValues(context.Background(), api.ListTopFacetValuesRequestObject{
		MediaType: api.MediaTypeAnime, Params: api.ListTopFacetValuesParams{Field: api.FacetFieldStudio}}); err != nil || fake.gotLimit != 8+1 {
		t.Fatalf("不给 limit 应按 8 (下游 8+1), 实际 %d err=%v", fake.gotLimit, err)
	}
}

// ===== 标签配图 =====

type tagFakeAnime struct {
	animev1connect.AnimeServiceClient
}

func (tagFakeAnime) ListUsedTagCounts(context.Context, *connect.Request[animev1.ListUsedTagCountsRequest]) (*connect.Response[animev1.ListUsedTagCountsResponse], error) {
	return connect.NewResponse(&animev1.ListUsedTagCountsResponse{Items: []*animev1.TagCount{
		{TagId: 1, Count: 9, ImageUrl: "https://cdn/x.jpg"},
		{TagId: 2, Count: 3},
	}}), nil
}

func Test标签清单_带配图且没有就省略(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Anime: tagFakeAnime{}, Tag: fakeTagNames{}}}
	resp, err := h.ListMediaTags(context.Background(), api.ListMediaTagsRequestObject{MediaType: api.MediaTypeAnime})
	if err != nil {
		t.Fatal(err)
	}
	items := resp.(api.ListMediaTags200JSONResponse).Items
	if items[0].ImageUrl == nil || *items[0].ImageUrl != "https://cdn/x.jpg" {
		t.Fatalf("应带配图, 实际 %+v", items[0])
	}
	if items[1].ImageUrl != nil {
		t.Fatalf("没有图应省略, 实际 %q", *items[1].ImageUrl)
	}
}

// ===== 歌手与歌曲 =====

type artistFakeMusic struct {
	musicv1connect.MusicServiceClient
	byArtist, all int
	gotArtist     string
	gotName       string // 目录只要哪一位
}

func (f *artistFakeMusic) ListArtists(_ context.Context, r *connect.Request[musicv1.ListArtistsRequest]) (*connect.Response[musicv1.ListArtistsResponse], error) {
	f.gotName = r.Msg.GetName()
	return connect.NewResponse(&musicv1.ListArtistsResponse{Items: []*musicv1.ArtistSummary{
		{Name: "许嵩", AlbumCount: 23, CoverUrl: "c", SongCount: 180, FirstYear: 2006, LastYear: 2024, Country: "CN"},
		{Name: "黄龄", AlbumCount: 2},
	}}), nil
}

func (f *artistFakeMusic) ListSongsByArtist(_ context.Context, r *connect.Request[musicv1.ListSongsByArtistRequest]) (*connect.Response[musicv1.ListSongsByArtistResponse], error) {
	f.byArtist++
	f.gotArtist = r.Msg.GetArtist()
	return connect.NewResponse(&musicv1.ListSongsByArtistResponse{Page: &musicv1.SongPage{}}), nil
}

func (f *artistFakeMusic) ListSongs(context.Context, *connect.Request[musicv1.ListSongsRequest]) (*connect.Response[musicv1.ListSongsResponse], error) {
	f.all++
	return connect.NewResponse(&musicv1.ListSongsResponse{Page: &musicv1.SongPage{}}), nil
}

// 只要一位: 名字原样交给下游。
func Test歌手目录_只要一位(t *testing.T) {
	music := &artistFakeMusic{}
	name := "许嵩"
	if _, err := (&Handler{media: &client.MediaClients{Music: music}}).ListAlbumArtists(context.Background(),
		api.ListAlbumArtistsRequestObject{Params: api.ListAlbumArtistsParams{Name: &name}}); err != nil {
		t.Fatal(err)
	}
	if music.gotName != name {
		t.Errorf("下游应收到 %q, 实际 %q", name, music.gotName)
	}
}

func Test歌手目录_新字段与省略(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Music: &artistFakeMusic{}}}
	resp, err := h.ListAlbumArtists(context.Background(), api.ListAlbumArtistsRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	items := resp.(api.ListAlbumArtists200JSONResponse).Items
	x := items[0]
	if x.SongCount == nil || *x.SongCount != 180 || *x.FirstYear != 2006 || *x.LastYear != 2024 || *x.Country != "CN" {
		t.Fatalf("许嵩的新字段不对: %+v", x)
	}
	if y := items[1]; y.SongCount != nil || y.FirstYear != nil || y.LastYear != nil || y.Country != nil {
		t.Fatalf("0 / 空串应省略, 实际 %+v", y)
	}
}

// ⭐ artist 走 ListSongsByArtist; 不带走全部; 空串 400 (⛔ 不当成没带)。
func Test歌曲_按歌手筛(t *testing.T) {
	fake := &artistFakeMusic{}
	h := &Handler{media: &client.MediaClients{Music: fake}}
	if _, err := h.ListSongs(context.Background(), api.ListSongsRequestObject{Params: api.ListSongsParams{Artist: strp("许嵩")}}); err != nil {
		t.Fatal(err)
	}
	if fake.byArtist != 1 || fake.gotArtist != "许嵩" || fake.all != 0 {
		t.Fatalf("带 artist 应只调 ListSongsByArtist, 实际 %+v", fake)
	}
	if _, err := h.ListSongs(context.Background(), api.ListSongsRequestObject{}); err != nil || fake.all != 1 {
		t.Fatalf("不带 artist 应调 ListSongs, 实际 %+v err=%v", fake, err)
	}
	if _, err := h.ListSongs(context.Background(), api.ListSongsRequestObject{Params: api.ListSongsParams{Artist: strp("")}}); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("空 artist 应 400, 实际 %v", err)
	}
	if fake.byArtist != 1 || fake.all != 1 {
		t.Fatal("被拒的请求不该打到下游")
	}
}
