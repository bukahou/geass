package me

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ===== 假下游 =====
//
// ⚠️ 只实现本文件用到的方法, 其余返回 unimplemented ——
// 让"测试悄悄走到没预期的 RPC 上"变成一个显式失败而不是零值。

type fakeHistory struct {
	historyv1connect.HistoryServiceClient
	items []*historyv1.HistoryItem
	// untrackable: 模拟 history 对没有进度的类型 (音声等) 回答 trackable=false
	untrackable bool
	last        *historyv1.ListRequest
	prog        *historyv1.UpdateProgressResponse
}

func (f *fakeHistory) List(_ context.Context, req *connect.Request[historyv1.ListRequest]) (*connect.Response[historyv1.ListResponse], error) {
	f.last = req.Msg
	return connect.NewResponse(&historyv1.ListResponse{
		Page: &historyv1.Page{Items: f.items, Total: int64(len(f.items))},
	}), nil
}
func (f *fakeHistory) GetProgress(context.Context, *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	if f.untrackable {
		return connect.NewResponse(&historyv1.GetProgressResponse{}), nil
	}
	if len(f.items) == 0 {
		return connect.NewResponse(&historyv1.GetProgressResponse{Trackable: true}), nil
	}
	return connect.NewResponse(&historyv1.GetProgressResponse{Item: f.items[0], Trackable: true}), nil
}
func (f *fakeHistory) ListProgressByMedia(context.Context, *connect.Request[historyv1.ListProgressByMediaRequest]) (*connect.Response[historyv1.ListProgressByMediaResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, nil)
}
func (f *fakeHistory) ListProgressByType(context.Context, *connect.Request[historyv1.ListProgressByTypeRequest]) (*connect.Response[historyv1.ListProgressByTypeResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, nil)
}
func (f *fakeHistory) GetAnimeEpisodeProgress(context.Context, *connect.Request[historyv1.GetAnimeEpisodeProgressRequest]) (*connect.Response[historyv1.GetAnimeEpisodeProgressResponse], error) {
	return connect.NewResponse(&historyv1.GetAnimeEpisodeProgressResponse{}), nil
}
func (f *fakeHistory) RecordPlay(context.Context, *connect.Request[historyv1.RecordPlayRequest]) (*connect.Response[historyv1.RecordPlayResponse], error) {
	return connect.NewResponse(&historyv1.RecordPlayResponse{}), nil
}
func (f *fakeHistory) DiaryByMonth(context.Context, *connect.Request[historyv1.DiaryByMonthRequest]) (*connect.Response[historyv1.DiaryByMonthResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("me 包不该走到日记 RPC"))
}
func (f *fakeHistory) DiarySummary(context.Context, *connect.Request[historyv1.DiarySummaryRequest]) (*connect.Response[historyv1.DiarySummaryResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("me 包不该走到日记 RPC"))
}
func (f *fakeHistory) UpdateProgress(context.Context, *connect.Request[historyv1.UpdateProgressRequest]) (*connect.Response[historyv1.UpdateProgressResponse], error) {
	if f.prog == nil {
		f.prog = &historyv1.UpdateProgressResponse{ProgressPercent: 42.5, IsCompleted: false}
	}
	return connect.NewResponse(f.prog), nil
}

type fakeFavorite struct {
	favoritev1connect.FavoriteServiceClient
	items   []*favoritev1.FavoriteItem
	last    *favoritev1.ListRequest
	addErr  error
	remErr  error
	noop    bool // 新版下游: 重复操作回成功并带 already_favorited / not_favorited
	checked []int64
	// 评分: 记下下游收到的请求; rateErr 模拟下游的拒绝 (如 invalid_argument)
	setRating   *favoritev1.SetRatingRequest
	clearRating *favoritev1.ClearRatingRequest
	rateErr     error
}

func (f *fakeFavorite) List(_ context.Context, req *connect.Request[favoritev1.ListRequest]) (*connect.Response[favoritev1.ListResponse], error) {
	f.last = req.Msg
	return connect.NewResponse(&favoritev1.ListResponse{
		Page: &favoritev1.Page{Items: f.items, Total: int64(len(f.items))},
	}), nil
}
func (f *fakeFavorite) Add(context.Context, *connect.Request[favoritev1.AddRequest]) (*connect.Response[favoritev1.AddResponse], error) {
	if f.addErr != nil {
		return nil, f.addErr
	}
	return connect.NewResponse(&favoritev1.AddResponse{AlreadyFavorited: f.noop}), nil
}
func (f *fakeFavorite) Remove(context.Context, *connect.Request[favoritev1.RemoveRequest]) (*connect.Response[favoritev1.RemoveResponse], error) {
	if f.remErr != nil {
		return nil, f.remErr
	}
	return connect.NewResponse(&favoritev1.RemoveResponse{NotFavorited: f.noop}), nil
}
func (f *fakeFavorite) Check(context.Context, *connect.Request[favoritev1.CheckRequest]) (*connect.Response[favoritev1.CheckResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("测试不该走到 Check —— 批量端点必须走 BatchCheck"))
}
func (f *fakeFavorite) BatchCheck(_ context.Context, req *connect.Request[favoritev1.BatchCheckRequest]) (*connect.Response[favoritev1.BatchCheckResponse], error) {
	f.checked = req.Msg.GetMediaIds()
	return connect.NewResponse(&favoritev1.BatchCheckResponse{FavoritedIds: req.Msg.GetMediaIds()}), nil
}
func (f *fakeFavorite) SetRating(_ context.Context, req *connect.Request[favoritev1.SetRatingRequest]) (*connect.Response[favoritev1.SetRatingResponse], error) {
	f.setRating = req.Msg
	if f.rateErr != nil {
		return nil, f.rateErr
	}
	return connect.NewResponse(&favoritev1.SetRatingResponse{Stars: req.Msg.GetStars(), Unchanged: f.noop}), nil
}
func (f *fakeFavorite) ClearRating(_ context.Context, req *connect.Request[favoritev1.ClearRatingRequest]) (*connect.Response[favoritev1.ClearRatingResponse], error) {
	f.clearRating = req.Msg
	if f.rateErr != nil {
		return nil, f.rateErr
	}
	return connect.NewResponse(&favoritev1.ClearRatingResponse{NotRated: f.noop}), nil
}
func (f *fakeFavorite) CheckRatings(context.Context, *connect.Request[favoritev1.CheckRatingsRequest]) (*connect.Response[favoritev1.CheckRatingsResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("me 包不该走到 CheckRatings"))
}
func (f *fakeFavorite) ListMarks(context.Context, *connect.Request[favoritev1.ListMarksRequest]) (*connect.Response[favoritev1.ListMarksResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("me 包不该走到 ListMarks"))
}

func hist(id int64, mt string, pct float64, done bool) *historyv1.HistoryItem {
	return &historyv1.HistoryItem{
		MediaId: id, MediaType: mt, ProgressPercent: pct, IsCompleted: done,
		Episode: 1, WatchDuration: 60, TotalDuration: 600,
		PlayedAt:  timestamppb.New(time.Unix(1700000000, 0)),
		MediaInfo: &historyv1.MediaInfo{Id: id, Title: "T", CoverUrl: "http://x/c.jpg", MediaType: mt},
	}
}

// ===== 继续观看 =====

// 「接着看」的过滤全在下游: 网关要传「只要没看完的」与不含私密类型的类型集合 ——
// 断言的是"下游收到了什么", ⛔ 不是网关取回后自己滤 (那样会出现整页为空却有下一页)。
func Test继续观看_过滤交给下游(t *testing.T) {
	f := &fakeHistory{}
	h := &Handler{history: f}
	adult := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	if _, err := h.ListContinueWatching(adult, api.ListContinueWatchingRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if !f.last.GetUnfinishedOnly() {
		t.Fatal("应请求下游只要没看完的")
	}
	set := f.last.GetMediaTypes()
	if !slices.Contains(set, "anime") || !slices.Contains(set, "movie") {
		t.Fatalf("公开类型应在集合里: %v", set)
	}
	// ⭐ 有 content:adult 也一样: 私密空间的观看不进案头, 这不是权限门禁
	for _, adultType := range []string{"av", "ura_anime", "threed", "clip"} {
		if slices.Contains(set, adultType) {
			t.Fatalf("私密类型 %s 不该进『接着看』的集合: %v", adultType, set)
		}
	}
}

// nextCursor 按下游这一页的条数算: 下游满页就有下一页; 认不出类型而跳过的条目不影响翻页。
func Test继续观看_下游满页给下一页(t *testing.T) {
	items := make([]*historyv1.HistoryItem, 20)
	for i := range items {
		items[i] = hist(int64(i+1), "anime", 30, false)
	}
	items[0] = hist(1, "不存在的类型", 30, false)
	h := &Handler{history: &fakeHistory{items: items}}
	limit := 20
	out, err := h.ListContinueWatching(context.Background(),
		api.ListContinueWatchingRequestObject{Params: api.ListContinueWatchingParams{Limit: &limit}})
	if err != nil {
		t.Fatal(err)
	}
	r := out.(api.ListContinueWatching200JSONResponse)
	if len(r.Items) != 19 {
		t.Fatalf("认不出类型的那条应跳过, 留 19 条, 实际 %d", len(r.Items))
	}
	if r.NextCursor == nil {
		t.Fatal("下游满页时必须给 nextCursor")
	}
	// 对照: 下游不满一页 → 没有下一页
	h2 := &Handler{history: &fakeHistory{items: items[:5]}}
	out2, _ := h2.ListContinueWatching(context.Background(),
		api.ListContinueWatchingRequestObject{Params: api.ListContinueWatchingParams{Limit: &limit}})
	if out2.(api.ListContinueWatching200JSONResponse).NextCursor != nil {
		t.Fatal("对照失败: 不满一页却给了 nextCursor")
	}
}

// 存量脏数据 (认不出的 mediaType) 跳过该条, ⛔ 不是整页 500 也不是发一张空卡。
func Test历史_未知类型跳过(t *testing.T) {
	h := &Handler{history: &fakeHistory{items: []*historyv1.HistoryItem{
		hist(1, "anime", 10, false), hist(2, "不存在的类型", 10, false),
	}}}
	out, err := h.ListHistory(context.Background(), api.ListHistoryRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	got := out.(api.ListHistory200JSONResponse).Items
	if len(got) != 1 || got[0].MediaId != 1 {
		t.Fatalf("应只留下能认出类型的那条, 实际 %+v", got)
	}
}

// ⭐ 领域 (2026-10-11): 不传 domain = 只有公开, 由下游【在数据库里】过滤 (分页准确) ——
// 所以这里断言的是"下游收到了什么", ⛔ 不再是网关取回后自己滤。
func Test历史_缺省只要公开类型(t *testing.T) {
	f := &fakeHistory{}
	h := &Handler{history: f}
	adult := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	if _, err := h.ListHistory(adult, api.ListHistoryRequestObject{}); err != nil {
		t.Fatal(err)
	}
	set := f.last.GetMediaTypes()
	if f.last.GetMediaType() != "" || !slices.Contains(set, "anime") || slices.Contains(set, "av") || slices.Contains(set, "ura_anime") {
		t.Fatalf("缺省应只把公开类型交给下游, 实际 single=%q set=%v", f.last.GetMediaType(), set)
	}
	// 私密域: 只有成人类型
	d := api.ContentDomainPrivate
	if _, err := h.ListHistory(adult, api.ListHistoryRequestObject{Params: api.ListHistoryParams{Domain: &d}}); err != nil {
		t.Fatal(err)
	}
	if set := f.last.GetMediaTypes(); !slices.Contains(set, "av") || slices.Contains(set, "anime") {
		t.Fatalf("私密域应只把成人类型交给下游, 实际 %v", set)
	}
}

// ⭐ 点名查成人类型: 领域由它决定 —— 有权限时单类型下传 (里番翻成 ura_anime); 无权限 403, 在取数之前。
func Test历史_点名成人类型(t *testing.T) {
	f := &fakeHistory{}
	h := &Handler{history: f}
	mt := api.MediaTypeUraanime
	adult := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	if _, err := h.ListHistory(adult, api.ListHistoryRequestObject{Params: api.ListHistoryParams{MediaType: &mt}}); err != nil {
		t.Fatal(err)
	}
	if f.last.GetMediaType() != "ura_anime" || len(f.last.GetMediaTypes()) != 0 {
		t.Fatalf("下游应收到单类型 ura_anime, 实际 single=%q set=%v", f.last.GetMediaType(), f.last.GetMediaTypes())
	}
	plain := shared.WithPermissionSet(context.Background())
	if _, err := (&Handler{}).ListHistory(plain, api.ListHistoryRequestObject{Params: api.ListHistoryParams{MediaType: &mt}}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("无权限点名里番应 403, 实际 %v", err)
	}
}

// ⛔ 非法 mediaType 必须 400 —— 绝不能变成空串传下去 (空串 = 全部类型)。
func Test历史_非法类型不得静默变成全部(t *testing.T) {
	f := &fakeHistory{}
	h := &Handler{history: f}
	bad := api.MediaType("track")
	_, err := h.ListHistory(context.Background(),
		api.ListHistoryRequestObject{Params: api.ListHistoryParams{MediaType: &bad}})
	if err == nil {
		t.Fatal("非法 mediaType 应报错")
	}
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("期望 invalid_argument, 实际 %s", connect.CodeOf(err))
	}
	if f.last != nil {
		t.Fatal("非法类型不该打到下游")
	}
}

// ===== 进度 =====

func Test进度_百分比原样透出下游算的值(t *testing.T) {
	f := &fakeHistory{prog: &historyv1.UpdateProgressResponse{ProgressPercent: 77.7, IsCompleted: true}}
	h := &Handler{history: f}
	out, err := h.UpdatePlaybackProgress(context.Background(), api.UpdatePlaybackProgressRequestObject{
		Body: &api.ProgressInput{MediaType: api.MediaTypeAnime, MediaId: 1, WatchedSeconds: 100, TotalSeconds: 200},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := out.(api.UpdatePlaybackProgress200JSONResponse)
	// ⚠️ 断言的是"等于下游给的 77.7", 而不是"等于 100/200=50" ——
	// 后者会在网关自己算的时候仍然通过, 那就测不出"谁算的"这件事了。
	if r.ProgressPercent != 77.7 || !r.IsCompleted {
		t.Fatalf("应原样透出下游算的值 (77.7/true), 实际 %v/%v", r.ProgressPercent, r.IsCompleted)
	}
}

// 「下次从第几秒放」也原样透出; 下游没设 (旧版本) 时省略, ⛔ 不变成 0 —— 0 会让客户端从头放。
func Test进度_下次从第几秒放原样透出(t *testing.T) {
	seconds := func(v int32) *int32 { return &v }
	for name, down := range map[string]*int32{"看到一半": seconds(600), "看完了": seconds(0), "旧版下游没设": nil} {
		h := &Handler{history: &fakeHistory{prog: &historyv1.UpdateProgressResponse{ProgressPercent: 40, ResumeSeconds: down}}}
		out, err := h.UpdatePlaybackProgress(context.Background(), api.UpdatePlaybackProgressRequestObject{
			Body: &api.ProgressInput{MediaType: api.MediaTypeAnime, MediaId: 1, WatchedSeconds: 600, TotalSeconds: 1440},
		})
		if err != nil {
			t.Fatal(err)
		}
		got := out.(api.UpdatePlaybackProgress200JSONResponse).ResumeSeconds
		if (got == nil) != (down == nil) || (got != nil && *got != int(*down)) {
			t.Errorf("%s: 下游给 %v, 实际透出 %v", name, down, got)
		}
	}
}

func Test进度_总时长为零被挡住(t *testing.T) {
	h := &Handler{history: &fakeHistory{}}
	_, err := h.UpdatePlaybackProgress(context.Background(), api.UpdatePlaybackProgressRequestObject{
		Body: &api.ProgressInput{MediaType: api.MediaTypeAnime, MediaId: 1, WatchedSeconds: 10, TotalSeconds: 0},
	})
	if err == nil || connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("totalSeconds=0 应 400, 实际 %v", err)
	}
}

// 秒数转成下游的 int32 时会绕回 (变成负数或不相干的数) 并写进库 —— 超过上限的在转换之前就挡住。
func Test进度_秒数超过一天被挡住(t *testing.T) {
	const day = 24 * 60 * 60
	put := func(watched, total int) error {
		h := &Handler{history: &fakeHistory{}}
		_, err := h.UpdatePlaybackProgress(context.Background(), api.UpdatePlaybackProgressRequestObject{
			Body: &api.ProgressInput{MediaType: api.MediaTypeMovie, MediaId: 1, WatchedSeconds: watched, TotalSeconds: total},
		})
		return err
	}
	for _, ok := range [][2]int{{0, 1}, {17558, 17558}, {day, day}} {
		if err := put(ok[0], ok[1]); err != nil {
			t.Errorf("%v 应放行, 实际 %v", ok, err)
		}
	}
	for _, bad := range [][2]int{{day + 1, day}, {600, day + 1}, {math.MaxInt32, 1400}, {600, math.MaxInt32 + 1}, {1<<32 + 600, 1<<32 + 1400}} {
		if err := put(bad[0], bad[1]); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%v 应 invalid_argument, 实际 %v", bad, err)
		}
	}
}

// "从没看过"是 404, ⛔ 不是一个进度为 0 的对象 (两者在 UI 上不同)。
func Test进度_没有记录返回404(t *testing.T) {
	h := &Handler{history: &fakeHistory{}}
	_, err := h.GetPlaybackProgress(context.Background(), api.GetPlaybackProgressRequestObject{
		Params: api.GetPlaybackProgressParams{MediaType: api.MediaTypeMovie, MediaId: 9},
	})
	if err == nil || connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("期望 not_found, 实际 %v", err)
	}
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Message() != "history 未找到" {
		t.Fatalf("对外文案应与 history 直接回 NotFound 时一致, 实际 %v", err)
	}

	// 按集查: history 回空 item 同样是 404
	ep := 2
	_, err = h.GetPlaybackProgress(context.Background(), api.GetPlaybackProgressRequestObject{
		Params: api.GetPlaybackProgressParams{MediaType: api.MediaTypeAnime, MediaId: 9, Episode: &ep},
	})
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("按集查没有记录期望 not_found, 实际 %v", err)
	}
}

// 没有进度的类型: history 照实回答 trackable=false (不报错), 对外仍是 400 + 原来的文案。
func Test进度_没有进度的类型回400(t *testing.T) {
	h := &Handler{history: &fakeHistory{untrackable: true}}
	adult := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	_, err := h.GetPlaybackProgress(adult, api.GetPlaybackProgressRequestObject{
		Params: api.GetPlaybackProgressParams{MediaType: api.MediaTypeSong, MediaId: 9},
	})
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInvalidArgument || ce.Message() != "mediaType 'song' 不在白名单" {
		t.Fatalf("期望 invalid_argument「mediaType 'song' 不在白名单」, 实际 %v", err)
	}
}

// episode 只对 anime 有意义 —— 别的类型带它进来会拿到空结果, 而空结果与
// "真的没看过"无法区分, 所以在网关说清楚。
func Test进度_非动漫带集号被拒(t *testing.T) {
	h := &Handler{history: &fakeHistory{}}
	ep := 3
	_, err := h.GetPlaybackProgress(context.Background(), api.GetPlaybackProgressRequestObject{
		Params: api.GetPlaybackProgressParams{MediaType: api.MediaTypeMovie, MediaId: 9, Episode: &ep},
	})
	if err == nil || connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("期望 invalid_argument, 实际 %v", err)
	}
}

// ===== 收藏 =====

// ⭐ 幂等: 重复收藏 / 重复取消都必须是 204。
// 弱网重试是常态, 让客户端为 409/404 写分支只会到处漏。
// 新版下游 (成功 + 没有改动的布尔字段) 与旧版下游 (AlreadyExists / NotFound, 滚动发布期间) 都要是 204。
func Test收藏_重复操作是幂等的(t *testing.T) {
	for name, f := range map[string]*fakeFavorite{
		"旧版下游": {
			addErr: connect.NewError(connect.CodeAlreadyExists, errors.New("已收藏")),
			remErr: connect.NewError(connect.CodeNotFound, errors.New("未收藏")),
		},
		"新版下游": {noop: true},
	} {
		h := &Handler{favorite: f}
		if resp, err := h.AddFavorite(context.Background(), api.AddFavoriteRequestObject{
			Body: &api.MediaRef{MediaType: api.MediaTypeAnime, MediaId: 1}}); err != nil {
			t.Fatalf("%s: 重复收藏应当作成功, 实际 %v", name, err)
		} else if _, ok := resp.(api.AddFavorite204Response); !ok {
			t.Fatalf("%s: 重复收藏应 204, 实际 %T", name, resp)
		}
		if resp, err := h.RemoveFavorite(context.Background(), api.RemoveFavoriteRequestObject{
			MediaType: api.MediaTypeAnime, Id: 1}); err != nil {
			t.Fatalf("%s: 重复取消应当作成功, 实际 %v", name, err)
		} else if _, ok := resp.(api.RemoveFavorite204Response); !ok {
			t.Fatalf("%s: 重复取消应 204, 实际 %T", name, resp)
		}
	}
	// 对照: 别的错误必须照常抛出 —— 否则上面的"吞掉"会把真故障也吞了。
	h2 := &Handler{favorite: &fakeFavorite{addErr: connect.NewError(connect.CodeUnavailable, errors.New("下游挂了"))}}
	if _, err := h2.AddFavorite(context.Background(), api.AddFavoriteRequestObject{
		Body: &api.MediaRef{MediaType: api.MediaTypeAnime, MediaId: 1}}); err == nil {
		t.Fatal("对照失败: 非 already_exists 的错误被吞掉了")
	}
}

func Test批量查收藏_解析与截断(t *testing.T) {
	f := &fakeFavorite{}
	h := &Handler{favorite: f}
	// 脏值跳过而不是整页 400。
	if _, err := h.CheckFavorites(context.Background(), api.CheckFavoritesRequestObject{
		Params: api.CheckFavoritesParams{MediaType: api.MediaTypeAnime, Ids: "1, 2,,abc,-3, 4"},
	}); err != nil {
		t.Fatal(err)
	}
	if len(f.checked) != 3 {
		t.Fatalf("应解析出 3 个合法 id, 实际 %v", f.checked)
	}
	// 超限截断, ⛔ 不是 400。
	long := ""
	for i := 1; i <= batchCheckMax+50; i++ {
		if i > 1 {
			long += ","
		}
		long += itoa(i)
	}
	if _, err := h.CheckFavorites(context.Background(), api.CheckFavoritesRequestObject{
		Params: api.CheckFavoritesParams{MediaType: api.MediaTypeAnime, Ids: long},
	}); err != nil {
		t.Fatal(err)
	}
	if len(f.checked) != batchCheckMax {
		t.Fatalf("应截断到 %d 个, 实际 %d", batchCheckMax, len(f.checked))
	}
	// 空输入不打下游。
	f.checked = nil
	if _, err := h.CheckFavorites(context.Background(), api.CheckFavoritesRequestObject{
		Params: api.CheckFavoritesParams{MediaType: api.MediaTypeAnime, Ids: " , ,"},
	}); err != nil {
		t.Fatal(err)
	}
	if f.checked != nil {
		t.Fatal("空输入不该打下游")
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

// domain=private: 只有私密类型, 仍只要没看完的; 无 content:adult → 403, 且在调下游之前。
func Test继续观看_私密域(t *testing.T) {
	f := &fakeHistory{}
	h := &Handler{history: f}
	private := api.ContentDomainPrivate
	req := api.ListContinueWatchingRequestObject{Params: api.ListContinueWatchingParams{Domain: &private}}
	if _, err := h.ListContinueWatching(shared.WithPermissionSet(context.Background()), req); connect.CodeOf(err) != connect.CodePermissionDenied || f.last != nil {
		t.Fatalf("无权者应 403 且不调下游, 实际 err=%v last=%v", err, f.last)
	}
	adult := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	if _, err := h.ListContinueWatching(adult, req); err != nil {
		t.Fatal(err)
	}
	set := f.last.GetMediaTypes()
	if !f.last.GetUnfinishedOnly() || !slices.Contains(set, "av") || !slices.Contains(set, "ura_anime") || slices.Contains(set, "anime") {
		t.Fatalf("私密域应只要私密类型且只要没看完的: unfinished=%v set=%v", f.last.GetUnfinishedOnly(), set)
	}
}
