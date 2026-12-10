package me

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// countingHistory / countingFavorite 记下游被调了几次: 门禁挡住时下游一次都不该被调。
type countingHistory struct {
	*fakeHistory
	calls int
}

func (c *countingHistory) RecordPlay(ctx context.Context, r *connect.Request[historyv1.RecordPlayRequest]) (*connect.Response[historyv1.RecordPlayResponse], error) {
	c.calls++
	return c.fakeHistory.RecordPlay(ctx, r)
}
func (c *countingHistory) UpdateProgress(ctx context.Context, r *connect.Request[historyv1.UpdateProgressRequest]) (*connect.Response[historyv1.UpdateProgressResponse], error) {
	c.calls++
	return c.fakeHistory.UpdateProgress(ctx, r)
}
func (c *countingHistory) GetProgress(ctx context.Context, r *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	c.calls++
	return c.fakeHistory.GetProgress(ctx, r)
}

type countingFavorite struct {
	*fakeFavorite
	calls int
}

func (c *countingFavorite) Add(ctx context.Context, r *connect.Request[favoritev1.AddRequest]) (*connect.Response[favoritev1.AddResponse], error) {
	c.calls++
	return c.fakeFavorite.Add(ctx, r)
}

// 成人类型的写入与按作品查进度: 无 content:adult 一律 403 且不调下游。
// 阳性对照: 同一请求换成有权限的调用者、或换成公开类型, 都要调到下游。
func Test成人门禁_播放上报收藏与进度查询(t *testing.T) {
	noPerm := shared.WithPermissionSet(context.Background())
	withPerm := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)

	type call func(ctx context.Context, h *Handler, mt api.MediaType) error
	calls := map[string]call{
		"开始播放": func(ctx context.Context, h *Handler, mt api.MediaType) error {
			_, err := h.RecordPlaybackStarted(ctx, api.RecordPlaybackStartedRequestObject{
				Body: &api.RecordPlaybackStartedJSONRequestBody{MediaType: mt, MediaId: 1}})
			return err
		},
		"上报进度": func(ctx context.Context, h *Handler, mt api.MediaType) error {
			_, err := h.UpdatePlaybackProgress(ctx, api.UpdatePlaybackProgressRequestObject{
				Body: &api.ProgressInput{MediaType: mt, MediaId: 1, WatchedSeconds: 10, TotalSeconds: 100}})
			return err
		},
		"按作品查进度": func(ctx context.Context, h *Handler, mt api.MediaType) error {
			_, err := h.GetPlaybackProgress(ctx, api.GetPlaybackProgressRequestObject{
				Params: api.GetPlaybackProgressParams{MediaType: mt, MediaId: 1}})
			return err
		},
		"收藏": func(ctx context.Context, h *Handler, mt api.MediaType) error {
			_, err := h.AddFavorite(ctx, api.AddFavoriteRequestObject{Body: &api.MediaRef{MediaType: mt, MediaId: 1}})
			return err
		},
	}

	// voice 也是私密类型: 收藏与播放记录放开后, 门禁与 av 相同
	for _, adult := range []api.MediaType{api.MediaTypeAv, api.MediaTypeVoice} {
		for name, run := range calls {
			hist := &countingHistory{fakeHistory: &fakeHistory{}}
			fav := &countingFavorite{fakeFavorite: &fakeFavorite{}}
			h := &Handler{history: hist, favorite: fav}
			downstream := func() int { return hist.calls + fav.calls }

			if err := run(noPerm, h, adult); connect.CodeOf(err) != connect.CodePermissionDenied {
				t.Errorf("%s: 无权限写 %s 应 403, 实际 %v", name, adult, err)
			}
			if downstream() != 0 {
				t.Errorf("%s: 被拒时不该调下游, 实际调了 %d 次", name, downstream())
			}
			if err := run(withPerm, h, adult); connect.CodeOf(err) == connect.CodePermissionDenied {
				t.Errorf("%s: 有权限时 %s 不该被拒: %v", name, adult, err)
			}
			if err := run(noPerm, h, api.MediaTypeAnime); connect.CodeOf(err) == connect.CodePermissionDenied {
				t.Errorf("%s: 公开类型不该被拒: %v", name, err)
			}
			if downstream() != 2 {
				t.Errorf("%s: 有权限与公开类型两次都应调到下游, 实际 %d 次", name, downstream())
			}
		}
	}
}
