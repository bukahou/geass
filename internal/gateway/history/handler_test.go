package history

import (
	"context"
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass/gen/openapi"
	v2shared "github.com/bukahou/geass/internal/gateway/v2/shared"
)

// fakeHistory 记下游被调的次数与最后一次列表请求; 未覆盖的方法走嵌入的 nil 接口 (被调到即 panic, 测试会失败)。
type fakeHistory struct {
	historyv1connect.HistoryServiceClient
	calls    int
	lastList *historyv1.ListRequest
	// progress 非空时 GetProgress 回它 (模拟「没有记录」「此类型没有进度」)
	progress *historyv1.GetProgressResponse
}

func (f *fakeHistory) List(_ context.Context, r *connect.Request[historyv1.ListRequest]) (*connect.Response[historyv1.ListResponse], error) {
	f.calls++
	f.lastList = r.Msg
	return connect.NewResponse(&historyv1.ListResponse{Page: &historyv1.Page{}}), nil
}
func (f *fakeHistory) RecordPlay(context.Context, *connect.Request[historyv1.RecordPlayRequest]) (*connect.Response[historyv1.RecordPlayResponse], error) {
	f.calls++
	return connect.NewResponse(&historyv1.RecordPlayResponse{}), nil
}
func (f *fakeHistory) UpdateProgress(context.Context, *connect.Request[historyv1.UpdateProgressRequest]) (*connect.Response[historyv1.UpdateProgressResponse], error) {
	f.calls++
	return connect.NewResponse(&historyv1.UpdateProgressResponse{}), nil
}
func (f *fakeHistory) GetProgress(context.Context, *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	f.calls++
	if f.progress != nil {
		return connect.NewResponse(f.progress), nil
	}
	return connect.NewResponse(&historyv1.GetProgressResponse{Item: &historyv1.HistoryItem{}, Trackable: true}), nil
}
func (f *fakeHistory) GetAnimeEpisodeProgress(context.Context, *connect.Request[historyv1.GetAnimeEpisodeProgressRequest]) (*connect.Response[historyv1.GetAnimeEpisodeProgressResponse], error) {
	f.calls++
	return connect.NewResponse(&historyv1.GetAnimeEpisodeProgressResponse{}), nil
}

var (
	noPerm   = v2shared.WithPermissionSet(context.Background())
	withPerm = v2shared.WithPermissionSet(context.Background(), v2shared.PermContentAdult)
)

// v1 历史的写入与按作品查进度: 无 content:adult 时成人类型一律 403 且不调下游。
// 阳性对照: 有权限、或公开类型, 都要调到下游。
func Test成人门禁_v1历史写入与进度(t *testing.T) {
	calls := map[string]func(ctx context.Context, h *Handler, mt string) error{
		"记录播放": func(ctx context.Context, h *Handler, mt string) error {
			_, err := h.RecordPlay(ctx, api.RecordPlayRequestObject{Body: &api.RecordPlayJSONRequestBody{MediaType: mt, MediaId: 1}})
			return err
		},
		"上报进度": func(ctx context.Context, h *Handler, mt string) error {
			_, err := h.UpdateProgress(ctx, api.UpdateProgressRequestObject{Body: &api.UpdateProgressJSONRequestBody{
				MediaType: mt, MediaId: 1, WatchDuration: 10, TotalDuration: 100}})
			return err
		},
		"查进度": func(ctx context.Context, h *Handler, mt string) error {
			_, err := h.GetProgressPost(ctx, api.GetProgressPostRequestObject{Body: &api.GetProgressPostJSONRequestBody{MediaType: mt, MediaId: 1}})
			return err
		},
	}
	for name, run := range calls {
		f := &fakeHistory{}
		h := NewHandler(f)
		if err := run(noPerm, h, "ura_anime"); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s: 无权限 ura_anime 应 403, 实际 %v", name, err)
		}
		if f.calls != 0 {
			t.Errorf("%s: 被拒时不该调下游, 实际 %d 次", name, f.calls)
		}
		if err := run(withPerm, h, "ura_anime"); err != nil {
			t.Errorf("%s: 有权限应成功: %v", name, err)
		}
		if err := run(noPerm, h, "anime"); err != nil {
			t.Errorf("%s: 公开类型应成功: %v", name, err)
		}
		if f.calls != 2 {
			t.Errorf("%s: 应调到下游 2 次, 实际 %d", name, f.calls)
		}
	}
}

// v1 历史列表不带类型时: 无权限只查公开类型, 有权限查全部; 点名成人类型而无权限 403。
func Test成人门禁_v1历史列表(t *testing.T) {
	f := &fakeHistory{}
	h := NewHandler(f)

	if _, err := h.QueryHistory(noPerm, api.QueryHistoryRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if f.lastList.GetMediaType() != "" || len(f.lastList.GetMediaTypes()) == 0 {
		t.Fatalf("不带类型时应按类型集合过滤, 实际 %+v", f.lastList)
	}
	for _, adult := range []string{"av", "ura_anime", "threed", "clip"} {
		if slices.Contains(f.lastList.GetMediaTypes(), adult) {
			t.Errorf("无权限的类型集合不该含 %s: %v", adult, f.lastList.GetMediaTypes())
		}
	}
	if !slices.Contains(f.lastList.GetMediaTypes(), "anime") {
		t.Errorf("无权限的类型集合应含 anime: %v", f.lastList.GetMediaTypes())
	}

	if _, err := h.QueryHistory(withPerm, api.QueryHistoryRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.lastList.GetMediaTypes(), "ura_anime") {
		t.Errorf("有权限时类型集合应含 ura_anime: %v", f.lastList.GetMediaTypes())
	}

	av := "av"
	before := f.calls
	_, err := h.QueryHistory(noPerm, api.QueryHistoryRequestObject{Body: &api.QueryHistoryJSONRequestBody{MediaType: &av}})
	if connect.CodeOf(err) != connect.CodePermissionDenied || f.calls != before {
		t.Errorf("无权限点名 av 应 403 且不调下游, 实际 err=%v 调用 %d 次", err, f.calls-before)
	}
}

// v1 按作品查进度: history 把「没有记录」「此类型没有进度」当正常结果回来,
// 对外仍照旧是 404 / 400 + 原来的文案 (⛔ 不能变成 200 空对象)。
func Test进度_v1没有记录与没有进度的类型照旧(t *testing.T) {
	cases := []struct {
		name    string
		mt      string
		resp    *historyv1.GetProgressResponse
		code    connect.Code
		message string
	}{
		{"没有记录", "movie", &historyv1.GetProgressResponse{Trackable: true}, connect.CodeNotFound, "history 未找到"},
		{"没有进度的类型", "album", &historyv1.GetProgressResponse{}, connect.CodeInvalidArgument, "mediaType 'album' 不在白名单"},
	}
	for _, c := range cases {
		h := NewHandler(&fakeHistory{progress: c.resp})
		_, err := h.GetProgressPost(withPerm, api.GetProgressPostRequestObject{Body: &api.GetProgressPostJSONRequestBody{MediaType: c.mt, MediaId: 1}})
		var ce *connect.Error
		if !errors.As(err, &ce) || ce.Code() != c.code || ce.Message() != c.message {
			t.Fatalf("%s: 期望 %v「%s」, 实际 %v", c.name, c.code, c.message, err)
		}
	}
	h := NewHandler(&fakeHistory{})
	_, err := h.GetAnimeEpisodeProgressPost(noPerm, api.GetAnimeEpisodeProgressPostRequestObject{Body: &api.GetAnimeEpisodeProgressPostJSONRequestBody{AnimeId: 1, Episode: 1}})
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeNotFound || ce.Message() != "history 未找到" {
		t.Fatalf("按集查没有记录: 期望 not_found「history 未找到」, 实际 %v", err)
	}
}
