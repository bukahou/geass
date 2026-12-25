package detail

import (
	"context"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ⛔⛔ 门禁必须在【取数之前】: media 传 nil, 无权时若还去取数就会 panic。
// ⇒ 这条测试一旦有人把门禁挪到取数之后, 会以 panic 的形式炸掉而不是静默通过。
func Test详情_成人门禁在取数之前(t *testing.T) {
	h := &Handler{} // media / history / favorite 全是 nil
	ctx := shared.WithPermissionSet(context.Background())
	_, err := h.GetMediaDetail(ctx, api.GetMediaDetailRequestObject{MediaType: api.MediaTypeAv, Id: 1})
	if err == nil {
		t.Fatal("无 content:adult 时应被拒绝")
	}
	if got := connect.CodeOf(err); got != connect.CodePermissionDenied {
		t.Fatalf("期望 permission_denied, 实际 %s", got)
	}
}

// 对照: 非成人类型不受门禁影响 —— 会走到取数 (media 为 nil ⇒ panic),
// 所以这里改用 fetchCore 之外能判定的方式: 直接问那张共享的判据表。
func Test详情_判据表与browse同一份(t *testing.T) {
	if !shared.IsAdultType(api.MediaTypeAv) || shared.IsAdultType(api.MediaTypeAnime) {
		t.Fatal("成人判据表被改坏了 —— 它是 browse 与 detail 共用的唯一一份")
	}
}

// ===== 分集形状收敛 =====
//
// ⭐ 下游有四种形状, 契约只有一个 Episode 列表。这一组守的就是那次收敛。

func Test分集_动漫的嵌套形状(t *testing.T) {
	title := "第一话"
	got := episodesFromViews([]*animev1.EpisodeView{
		{Episode: &animev1.Episode{EpisodeNum: 1, Title: title}, Url: "http://x/1.m3u8"},
		{Episode: &animev1.Episode{EpisodeNum: 2}, Url: "http://x/2.m3u8"},
		{Episode: &animev1.Episode{EpisodeNum: 3}, Url: ""}, // ⚠️ 空 url 跳过
	})
	if len(got) != 2 {
		t.Fatalf("空 url 的分集应跳过, 实际留下 %d 条", len(got))
	}
	if got[0].Num != 1 || got[0].Title == nil || *got[0].Title != title {
		t.Fatalf("集号/标题映射错了: %+v", got[0])
	}
	if got[1].Title != nil {
		t.Fatal("无标题时不该发一个空字符串标题")
	}
}

// ⚠️ drama 的 EpisodeView 是【扁的】而 anime 的是嵌套的 ——
// 这条守的是"没有把两者当成同一种形状"。
func Test分集_剧集的扁平形状(t *testing.T) {
	got := episodesFromDramaViews([]*dramav1.EpisodeView{
		{EpisodeNum: 7, Url: "http://x/7.m3u8", Title: "第七集"},
	})
	if len(got) != 1 || got[0].Num != 7 {
		t.Fatalf("扁平形状映射错了: %+v", got)
	}
	if got[0].Title == nil || *got[0].Title != "第七集" {
		t.Fatalf("标题丢了: %+v", got[0])
	}
}

// ⭐ 单集资源也返回【一个列表】—— 客户端因此不必判断单集还是多集。
func Test分集_单集资源包成一条(t *testing.T) {
	got := singleEpisode("http://x/full.m3u8")
	if len(got) != 1 || got[0].Num != 1 {
		t.Fatalf("单集应包成一条 num=1, 实际 %+v", got)
	}
	// 没有 url 时给空列表而不是一条 url 为空的分集 (那会让播放器静默失败)。
	if n := len(singleEpisode("")); n != 0 {
		t.Fatalf("无 url 时应为空列表, 实际 %d 条", n)
	}
}

// ⚠️ 曲目号取专辑里的 position 而不是数组下标: 缺号时用下标会让第 5 首显示成第 4 首,
// 而那种错没有任何报错。
func Test分集_曲目用曲目号而非下标(t *testing.T) {
	got := episodesFromSongs([]*musicv1.Song{
		{Title: "A", Url: "http://x/1.mp3", Duration: 200, Albums: []*musicv1.AlbumRef{{AlbumId: 9, Position: 1}}},
		{Title: "E", Url: "http://x/5.mp3", Duration: 300, Lyrics: "词", Albums: []*musicv1.AlbumRef{{AlbumId: 9, Position: 5}}},
	})
	if len(got) != 2 {
		t.Fatalf("应有 2 首, 实际 %d", len(got))
	}
	if got[1].Num != 5 {
		t.Fatalf("第二首的 num 应是 5 (曲目号) 而不是 2 (下标), 实际 %d", got[1].Num)
	}
	if got[1].DurationSeconds == nil || *got[1].DurationSeconds != 300 {
		t.Fatalf("时长丢了: %+v", got[1])
	}
	if got[1].Lyrics == nil || got[0].Lyrics != nil {
		t.Fatal("歌词应只在有的那首上带")
	}
}

// ===== facet =====

func Test属性_空值不出chip(t *testing.T) {
	got := facets(
		facet(api.FacetFieldStudio, "WHITE FOX"),
		facet(api.FacetFieldDirector, ""), // 空 → 不出
	)
	if len(got) != 1 || got[0].Field != api.FacetFieldStudio {
		t.Fatalf("空值属性不该出 chip, 实际 %+v", got)
	}
}

// 多值属性: value 给第一个 (展示), values 给全部 (客户端可渲染多个 chip)。
func Test属性_多值拆开(t *testing.T) {
	got := multiFacet(api.FacetFieldActor, " 甲, 乙 ,, 丙 ")
	if got == nil {
		t.Fatal("有值时不该返回 nil")
	}
	if got.Value != "甲" {
		t.Fatalf("value 应是第一个, 实际 %q", got.Value)
	}
	if got.Values == nil || len(*got.Values) != 3 {
		t.Fatalf("应拆出 3 个 (空项丢弃), 实际 %v", got.Values)
	}
	if multiFacet(api.FacetFieldActor, " , ") != nil {
		t.Fatal("全是空项时应返回 nil")
	}
}

// fakeLib 只实现 CheckFollows: 「能不能追」由它说了算 (模拟 library 的业务规则)。
type fakeLib struct {
	libraryv1connect.LibraryServiceClient // 嵌入: 未覆盖的方法被调到就 panic
	followable                            bool
	collectable                           bool
	down                                  bool
	followed                              []int64
}

func (f fakeLib) CheckFollows(context.Context, *connect.Request[libraryv1.CheckFollowsRequest]) (*connect.Response[libraryv1.CheckFollowsResponse], error) {
	if f.down {
		return nil, connect.NewError(connect.CodeUnavailable, nil)
	}
	return connect.NewResponse(&libraryv1.CheckFollowsResponse{FollowedIds: f.followed, Followable: f.followable, Collectable: f.collectable}), nil
}

// ⭐ 「能不能追」原样取自 library, ⛔ 网关不再按自己的类型表判断 ——
// 以前网关与前端各有一份, 前端那份把电影 / AV 也当成可追, 出现了一个点了必报错的按钮。
// 阴性对照: 网关若忽略 followable (例如按类型表恒为 true), 第一段断言失败。
func Test追番态_能不能追取自library(t *testing.T) {
	ctx := loggedIn()
	h := &Handler{lib: fakeLib{followable: false}}
	s, _ := h.myState(ctx, api.MediaTypeMovie, 1)
	if s == nil || s.CanFollow == nil || *s.CanFollow {
		t.Fatalf("library 说不可追 ⇒ canFollow=false, 实际 %+v", s)
	}
	if s.IsFollowing != nil {
		t.Fatalf("不可追时不该带 isFollowing, 实际 %v", *s.IsFollowing)
	}

	h = &Handler{lib: fakeLib{followable: true, followed: []int64{1}}}
	s, _ = h.myState(ctx, api.MediaTypeAnime, 1)
	if s == nil || s.CanFollow == nil || !*s.CanFollow || s.IsFollowing == nil || !*s.IsFollowing {
		t.Fatalf("library 说可追且已追 ⇒ canFollow=true, isFollowing=true, 实际 %+v", s)
	}
}

// 三个下游全不可用时 myState 整个省略 —— ⛔ 不发一个"未收藏/未追/进度 0"的默认值,
// 那会把"查不到"显示成"没看过", 而续播位置错了会直接从头开始放。
func Test追番态_全部下游为空时省略myState(t *testing.T) {
	h := &Handler{} // history / favorite / lib 全 nil
	if s, _ := h.myState(loggedIn(), api.MediaTypeAnime, 1); s != nil {
		t.Fatalf("下游全不可用时应省略 myState, 实际 %+v", s)
	}
}

// ⭐⭐ 这一条守的是【接线】, ⛔ 不是 helper 本身。
//
// multiFacet / facet 各自都是对的 —— 2026-09-12 的缺陷在于 movie 的
// director / country 接到了 facet() 上, 而那两列实测是逗号分隔的多值
// (director 12/56 行含逗号, country 9/56)。后果是整串被当成一个 token
// 发给下游的 FIND_IN_SET ⇒ 【200 + 空列表, 零报错】。
//
// ⚠️ 测 helper 抓不到这个 —— 两个 helper 分开看都没问题。
// ⇒ 必须打到装配结果上, 看"这个字段最终有没有被拆开"。
type fakeMovieClient struct {
	moviev1connect.MovieServiceClient // 嵌入: 未覆盖的方法被调到就 panic, 正是我们要的
	movie                             *moviev1.Movie
}

func (f fakeMovieClient) GetByID(context.Context, *connect.Request[moviev1.GetByIDRequest]) (*connect.Response[moviev1.GetByIDResponse], error) {
	return connect.NewResponse(&moviev1.GetByIDResponse{
		Detail: &moviev1.MovieDetail{Movie: f.movie},
	}), nil
}

func Test属性接线_movie的多值列必须被拆开(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Movie: fakeMovieClient{movie: &moviev1.Movie{
		Id: 30055, TitleCn: "疯狂动物城2",
		Actors:   "詹妮弗·古德温,杰森·贝特曼",
		Director: "贾里德·布什,拜恩·霍华德",
		Country:  "US,CA",
	}}}}

	c, err := h.fetchCore(context.Background(), api.MediaTypeMovie, 30055)
	if err != nil {
		t.Fatalf("取详情失败: %v", err)
	}

	byField := map[api.FacetField]api.DetailFacet{}
	for _, f := range c.facets {
		byField[f.Field] = f
	}
	// ⚠️ 三列同构, 三条都要断言 —— 只测 director 的话,
	// 下一个人把 country 改回 facet() 照样绿。
	for _, tc := range []struct {
		field api.FacetField
		first string
		n     int
	}{
		{api.FacetFieldActor, "詹妮弗·古德温", 2},
		{api.FacetFieldDirector, "贾里德·布什", 2},
		{api.FacetFieldCountry, "US", 2},
	} {
		f, ok := byField[tc.field]
		if !ok {
			t.Fatalf("%s 这条 chip 没出现", tc.field)
		}
		if f.Value != tc.first {
			t.Errorf("%s 的 value 应是第一个 token %q, 实际 %q —— "+
				"整串发下去会让 FIND_IN_SET 一个也匹配不上, 返回 200 + 空列表且零报错",
				tc.field, tc.first, f.Value)
		}
		if f.Values == nil || len(*f.Values) != tc.n {
			t.Errorf("%s 应拆出 %d 个, 实际 %v", tc.field, tc.n, f.Values)
		}
	}
}

// ⭐ 里番详情的三项新字段接线: 发售日 / 剧照 / 源画质。
// 用嵌入接口造只覆盖 GetByID 的 fake, 与上面 movie 那条同一手法。
type fakeUraAnimeClient struct {
	uraanimev1connect.UraAnimeServiceClient
	detail *uraanimev1.UraAnimeDetail
}

func (f fakeUraAnimeClient) GetByID(context.Context, *connect.Request[uraanimev1.GetByIDRequest]) (*connect.Response[uraanimev1.GetByIDResponse], error) {
	return connect.NewResponse(&uraanimev1.GetByIDResponse{Detail: f.detail}), nil
}

func Test详情接线_里番带发售日剧照与源画质(t *testing.T) {
	rel := time.Date(2026, 3, 26, 0, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	h := &Handler{media: &client.MediaClients{UraAnime: fakeUraAnimeClient{detail: &uraanimev1.UraAnimeDetail{
		UraAnime: &uraanimev1.UraAnime{
			Id: 300149, TitleJp: "OVAシスターブリーダー ＃3",
			ReleaseDate: timestamppb.New(rel), Resolution: "1080p",
		},
		Url:       "https://example.invalid/index.m3u8",
		StillUrls: []string{"https://example.invalid/stills/jp-1.jpg", "https://example.invalid/stills/jp-2.jpg"},
	}}}}

	c, err := h.fetchCore(context.Background(), api.MediaTypeUraanime, 300149)
	if err != nil {
		t.Fatalf("取详情失败: %v", err)
	}
	if c.releaseDate == nil || *c.releaseDate != "2026-03-26" {
		t.Errorf("发售日应为 2026-03-26, 实际 %v", c.releaseDate)
	}
	if len(c.stills) != 2 {
		t.Errorf("剧照应透传 2 张, 实际 %d —— 里番分支没接 still_urls", len(c.stills))
	}
	if c.resolution != "1080p" {
		t.Errorf("源画质应为 1080p, 实际 %q", c.resolution)
	}
}

// ⭐ 音声详情接线: 空封面、简介、播放地址、系列 facet; ⛔ 无作者 facet。
type fakeVoiceClient struct {
	voicev1connect.VoiceServiceClient
	detail *voicev1.VoiceDetail
}

func (f fakeVoiceClient) GetByID(context.Context, *connect.Request[voicev1.GetByIDRequest]) (*connect.Response[voicev1.GetByIDResponse], error) {
	return connect.NewResponse(&voicev1.GetByIDResponse{Detail: f.detail}), nil
}

// ListBySeries 同系列各集: 下游已按集号排好 (第 2 集、本集), 网关原样给 volumes。
// ⭐ 系列 = (出品方, 系列名): 网关必须带上本集的出品方, 不带 (只按名字) 时回空, 让断言失败。
func (f fakeVoiceClient) ListBySeries(_ context.Context, r *connect.Request[voicev1.ListBySeriesRequest]) (*connect.Response[voicev1.ListBySeriesResponse], error) {
	if r.Msg.GetSeries() != f.detail.GetVoice().GetSeries() || r.Msg.Studio == nil || r.Msg.GetStudio() != f.detail.GetVoice().GetStudio() {
		return connect.NewResponse(&voicev1.ListBySeriesResponse{Page: &voicev1.Page{}}), nil
	}
	return connect.NewResponse(&voicev1.ListBySeriesResponse{Page: &voicev1.Page{Items: []*voicev1.Voice{
		f.detail.GetVoice(), {Id: 7, Title: "（下）", Series: f.detail.GetVoice().GetSeries(), EpisodeNo: 2},
	}}}), nil
}

func Test详情接线_音声(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Voice: fakeVoiceClient{detail: &voicev1.VoiceDetail{
		Voice: &voicev1.Voice{Id: 6, Title: "出轨公公的寂寞儿媳（上）", Series: "出轨公公的寂寞儿媳", Studio: "步非烟", Season: 2,
			EpisodeNo: 1, Author: "小烟、小琳", Description: "简介全文", DurationSec: 2048},
		Url:    "https://example.invalid/videos/voice_hls/x/index.m3u8",
		TagIds: []int64{120100},
	}}}}
	c, err := h.fetchCore(context.Background(), api.MediaTypeVoice, 6)
	if err != nil {
		t.Fatalf("取详情失败: %v", err)
	}
	if c.card.CoverUrl != "" || c.desc != "简介全文" {
		t.Errorf("封面应为空串、简介应透传, 实际 cover=%q desc=%q", c.card.CoverUrl, c.desc)
	}
	if len(c.episodes) != 1 || c.episodes[0].Url == "" {
		t.Errorf("应有一条带播放地址的分集, 实际 %+v", c.episodes)
	}
	if len(c.facets) != 1 || c.facets[0].Field != api.FacetFieldSeries {
		t.Errorf("只应有系列 facet (作者是拼接串不做维度), 实际 %+v", c.facets)
	}
	// 同系列各集: 按 (出品方, 系列名) 取, 下游的顺序原样给, 含本集
	if len(c.volumes) != 2 || c.volumes[0].MediaId != 6 || c.volumes[1].MediaId != 7 {
		t.Errorf("volumes 应是同系列 (同出品方) 两集 [6 7], 实际 %+v", c.volumes)
	}
	if c.card.Maker == nil || *c.card.Maker != "步非烟" || c.card.SeasonNo == nil || *c.card.SeasonNo != 2 {
		t.Errorf("卡片应带出品方 (maker) 与季号, 实际 maker=%v seasonNo=%v", c.card.Maker, c.card.SeasonNo)
	}
}

// loggedIn 模拟网关验签后注入了 X-User-Id 的请求。
func loggedIn() context.Context {
	h := http.Header{}
	h.Set("X-User-Id", "00000000-0000-0000-0000-000000000001")
	return client.WithForwardedMetadata(context.Background(), h)
}

// ⭐ 访客 (免登录浏览): 只带「能不能追 / 能不能收藏」, ⛔ 不查进度、不带已追 / 已收藏。
// 阴性对照: fakeLib 回了 followed=[1] —— 网关若对访客也填 isFollowing, 断言失败;
// panicHistory 的 GetProgress 一旦被调到就判失败 (去掉 mystate.go 对访客跳过进度即可复现)。
func Test追番态_访客只带能不能追与能不能收藏(t *testing.T) {
	h := &Handler{lib: fakeLib{followable: true, followed: []int64{1}}, history: panicHistory{t: t}}
	s, _ := h.myState(context.Background(), api.MediaTypeAnime, 1)
	if s == nil || s.CanFollow == nil || !*s.CanFollow {
		t.Fatalf("访客也应拿到 canFollow=true, 实际 %+v", s)
	}
	if s.IsFollowing != nil || s.ProgressPercent != nil || s.IsFavorited != nil {
		t.Fatalf("访客不该带任何与「我」有关的字段, 实际 %+v", s)
	}
}

type panicHistory struct {
	historyv1connect.HistoryServiceClient
	t *testing.T
}

func (p panicHistory) GetProgress(context.Context, *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	p.t.Error("访客请求不该查进度")
	return nil, connect.NewError(connect.CodeNotFound, nil)
}
