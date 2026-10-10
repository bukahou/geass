package me

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ===== 假下游 =====
//
// ⚠️ 只实现本文件用到的方法, 其余返回 unimplemented ——
// 让"测试悄悄走到没预期的 RPC 上"变成一个显式失败而不是零值。

type fakeHistory struct {
	items []*historyv1.HistoryItem
	last  *historyv1.ListRequest
	prog  *historyv1.UpdateProgressResponse
}

func (f *fakeHistory) List(_ context.Context, req *connect.Request[historyv1.ListRequest]) (*connect.Response[historyv1.ListResponse], error) {
	f.last = req.Msg
	return connect.NewResponse(&historyv1.ListResponse{
		Page: &historyv1.Page{Items: f.items, Total: int64(len(f.items))},
	}), nil
}
func (f *fakeHistory) GetProgress(context.Context, *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	if len(f.items) == 0 {
		return connect.NewResponse(&historyv1.GetProgressResponse{}), nil
	}
	return connect.NewResponse(&historyv1.GetProgressResponse{Item: f.items[0]}), nil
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
	items   []*favoritev1.FavoriteItem
	last    *favoritev1.ListRequest
	addErr  error
	remErr  error
	checked []int64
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
	return connect.NewResponse(&favoritev1.AddResponse{}), nil
}
func (f *fakeFavorite) Remove(context.Context, *connect.Request[favoritev1.RemoveRequest]) (*connect.Response[favoritev1.RemoveResponse], error) {
	if f.remErr != nil {
		return nil, f.remErr
	}
	return connect.NewResponse(&favoritev1.RemoveResponse{}), nil
}
func (f *fakeFavorite) Toggle(context.Context, *connect.Request[favoritev1.ToggleRequest]) (*connect.Response[favoritev1.ToggleResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("测试不该走到 Toggle"))
}
func (f *fakeFavorite) Check(context.Context, *connect.Request[favoritev1.CheckRequest]) (*connect.Response[favoritev1.CheckResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("测试不该走到 Check —— 批量端点必须走 BatchCheck"))
}
func (f *fakeFavorite) BatchCheck(_ context.Context, req *connect.Request[favoritev1.BatchCheckRequest]) (*connect.Response[favoritev1.BatchCheckResponse], error) {
	f.checked = req.Msg.GetMediaIds()
	return connect.NewResponse(&favoritev1.BatchCheckResponse{FavoritedIds: req.Msg.GetMediaIds()}), nil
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

// ⭐ 这条守的是"接着看"这一行的定义: 只留看了一半的。
// ⚠️ 用例里刻意放了三种该被滤掉的: 已看完 / 0% / 恰好 90%。
func Test继续观看_只留看了一半的(t *testing.T) {
	h := &Handler{history: &fakeHistory{items: []*historyv1.HistoryItem{
		hist(1, "anime", 30, false),   // 留
		hist(2, "anime", 95, true),    // 滤: 已看完
		hist(3, "movie", 0, false),    // ⭐ 留: 刚点开播也算"正在看" (2026-09-10 改)
		hist(4, "drama", 90, false),   // 滤: 恰好到门槛 (与下游算 is_completed 的门槛一致)
		hist(5, "av", 89.9, false),    // 滤: 私密内容不进案头 (用户 2026-09-08 裁定)
		hist(6, "movie", 89.9, false), // 留: 差一点点
	}}}
	out, err := h.ListContinueWatching(context.Background(), api.ListContinueWatchingRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	got := out.(api.ListContinueWatching200JSONResponse).Items
	if len(got) != 3 {
		t.Fatalf("期望留下 3 条, 实际 %d 条: %+v", len(got), got)
	}
	// ⭐ id=3 是 pct=0 的"刚点开播" —— 它必须在。
	// ⚠️ 这条曾被 progressPercent > 0 排除, 而 /me/playback/started 产出的正是这种记录
	// ⇒ 那个端点当时对本列表【完全无效】。
	ids := []int64{got[0].MediaId, got[1].MediaId, got[2].MediaId}
	if ids[0] != 1 || ids[1] != 3 || ids[2] != 6 {
		t.Fatalf("留下的应是 1 / 3 / 6, 实际 %v", ids)
	}
	// ⭐ 第 5 条与第 6 条【进度完全相同】(89.9), 唯一差别是类型 ——
	// 所以 5 被滤掉只可能是私密规则干的, ⛔ 不可能是进度门槛顺带滤的。
	for _, g := range got {
		if g.MediaType == api.MediaTypeAv {
			t.Fatal("私密内容不该出现在案头的『接着看』里")
		}
	}
	// 对照: 全都该滤掉时必须真的空 —— 否则上面的 2 条可能来自"根本没过滤"。
	h2 := &Handler{history: &fakeHistory{items: []*historyv1.HistoryItem{
		hist(1, "anime", 100, true), hist(2, "anime", 95, true),
	}}}
	out2, _ := h2.ListContinueWatching(context.Background(), api.ListContinueWatchingRequestObject{})
	if n := len(out2.(api.ListContinueWatching200JSONResponse).Items); n != 0 {
		t.Fatalf("对照失败: 全部该滤掉却留下 %d 条", n)
	}
}

// ⚠️ nextCursor 按【下游返回的条数】算 —— 过滤掉多少条不改变下游还有没有下一页。
// ⛔ 若按过滤后的条数算, 一页全是已看完时就会变成"没有更多", 用户再也翻不到后面。
func Test继续观看_游标不受过滤影响(t *testing.T) {
	items := make([]*historyv1.HistoryItem, 20)
	for i := range items {
		items[i] = hist(int64(i+1), "anime", 100, true) // 全部会被滤掉
	}
	h := &Handler{history: &fakeHistory{items: items}}
	limit := 20
	out, err := h.ListContinueWatching(context.Background(),
		api.ListContinueWatchingRequestObject{Params: api.ListContinueWatchingParams{Limit: &limit}})
	if err != nil {
		t.Fatal(err)
	}
	r := out.(api.ListContinueWatching200JSONResponse)
	if len(r.Items) != 0 {
		t.Fatalf("本页应全被滤掉, 实际 %d 条", len(r.Items))
	}
	if r.NextCursor == nil {
		t.Fatal("下游满页时必须给 nextCursor —— 否则用户翻不到后面的未看完条目")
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

func Test进度_总时长为零被挡住(t *testing.T) {
	h := &Handler{history: &fakeHistory{}}
	_, err := h.UpdatePlaybackProgress(context.Background(), api.UpdatePlaybackProgressRequestObject{
		Body: &api.ProgressInput{MediaType: api.MediaTypeAnime, MediaId: 1, WatchedSeconds: 10, TotalSeconds: 0},
	})
	if err == nil || connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("totalSeconds=0 应 400, 实际 %v", err)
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
func Test收藏_重复操作是幂等的(t *testing.T) {
	h := &Handler{favorite: &fakeFavorite{
		addErr: connect.NewError(connect.CodeAlreadyExists, errors.New("已收藏")),
		remErr: connect.NewError(connect.CodeNotFound, errors.New("未收藏")),
	}}
	if _, err := h.AddFavorite(context.Background(), api.AddFavoriteRequestObject{
		Body: &api.MediaRef{MediaType: api.MediaTypeAnime, MediaId: 1}}); err != nil {
		t.Fatalf("重复收藏应当作成功, 实际 %v", err)
	}
	if _, err := h.RemoveFavorite(context.Background(), api.RemoveFavoriteRequestObject{
		MediaType: api.MediaTypeAnime, Id: 1}); err != nil {
		t.Fatalf("重复取消应当作成功, 实际 %v", err)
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
