package detail

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// resumeHistory 只管 GetProgress 的回答。
type resumeHistory struct {
	historyv1connect.HistoryServiceClient
	resp *historyv1.GetProgressResponse
}

func (f resumeHistory) GetProgress(context.Context, *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	if f.resp == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("history 不可用"))
	}
	return connect.NewResponse(f.resp), nil
}

func resumeDetail(t *testing.T, ctx context.Context, eps int32, resp *historyv1.GetProgressResponse) api.MediaDetail {
	t.Helper()
	h := &Handler{media: &client.MediaClients{Anime: fakeAnimeDetail{eps: eps}}, history: resumeHistory{resp: resp}}
	r, err := h.GetMediaDetail(ctx, api.GetMediaDetailRequestObject{MediaType: api.MediaTypeAnime, Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	return api.MediaDetail(r.(api.GetMediaDetail200JSONResponse))
}

// history 说从哪接着放, 详情照给; 「从头」换成选集里实际的第一集。
func Test详情_从哪接着放(t *testing.T) {
	at := func(episode, seconds int32) *historyv1.GetProgressResponse {
		return &historyv1.GetProgressResponse{Trackable: true, Resume: &historyv1.ResumePoint{Episode: episode, Seconds: seconds}}
	}
	for _, c := range []struct {
		name            string
		eps             int32
		resp            *historyv1.GetProgressResponse
		episode, second int
	}{
		{"没看过 / 看完", 12, at(0, 0), 1, 0},
		{"多集看到一半", 12, at(3, 500), 3, 500},
		{"刚换到第 3 集", 12, at(3, 0), 3, 0},
		{"单集看了一点", 1, at(1, 600), 1, 600},
		{"单集作品只有一集可放: 记在别的集号上也从那一秒接着放", 1, at(2, 600), 1, 600},
		{"那一集已经不在选集里 → 从头", 2, at(9, 500), 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := resumeDetail(t, loggedIn(), c.eps, c.resp).MyState
			if s == nil || s.ResumeEpisode == nil || s.ResumeSeconds == nil {
				t.Fatalf("取到了进度就一定要给, 实际 %+v", s)
			}
			if *s.ResumeEpisode != c.episode || *s.ResumeSeconds != c.second {
				t.Errorf("应从第 %d 集 %d 秒开始, 实际第 %d 集 %d 秒", c.episode, c.second, *s.ResumeEpisode, *s.ResumeSeconds)
			}
		})
	}
}

// ⛔ 取不到时两项都缺失: 给一个「第 1 集 0 秒」, 客户端就会从头放、并把从头的位置报上去盖掉真实进度。
func Test详情_不知道从哪接着放时两项都缺失(t *testing.T) {
	old := &historyv1.GetProgressResponse{Trackable: true, Item: &historyv1.HistoryItem{Episode: 3, WatchDuration: 500, TotalDuration: 1440},
		Episodes: []*historyv1.EpisodeProgress{{Episode: 3, WatchDuration: 500, TotalDuration: 1440}}}
	for _, c := range []struct {
		name string
		ctx  context.Context
		eps  int32
		resp *historyv1.GetProgressResponse
	}{
		{"进度取失败", loggedIn(), 12, nil},
		{"history 是没有这个字段的旧版本", loggedIn(), 12, old},
		{"访客", context.Background(), 12, nil},
		{"没有可播放的集", loggedIn(), 0, &historyv1.GetProgressResponse{Trackable: true, Resume: &historyv1.ResumePoint{}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := resumeDetail(t, c.ctx, c.eps, c.resp)
			if s := d.MyState; s != nil && (s.ResumeEpisode != nil || s.ResumeSeconds != nil) {
				t.Errorf("两项都不该给, 实际 %+v", s)
			}
			for _, e := range d.Episodes {
				if e.MyProgress != nil && e.MyProgress.ResumeSeconds != nil {
					t.Errorf("第 %d 集: 旧版本没说从第几秒开始, 不该给 0", e.Num)
				}
			}
		})
	}
}

// 各集自己的 resumeSeconds 照 history 给的搬, 0 也搬。
func Test详情_各集从第几秒接着放(t *testing.T) {
	d := resumeDetail(t, loggedIn(), 3, &historyv1.GetProgressResponse{Trackable: true, Resume: &historyv1.ResumePoint{Episode: 2, Seconds: 300},
		Episodes: []*historyv1.EpisodeProgress{
			{Episode: 1, WatchDuration: 1400, IsCompleted: true, ResumeSeconds: i32(0)},
			{Episode: 2, WatchDuration: 300, ResumeSeconds: i32(300)},
		}})
	for i, want := range []int{0, 300} {
		if p := d.Episodes[i].MyProgress; p == nil || p.ResumeSeconds == nil || *p.ResumeSeconds != want {
			t.Errorf("第 %d 集应给 %d, 实际 %+v", i+1, want, p)
		}
	}
	if d.Episodes[2].MyProgress != nil {
		t.Error("第 3 集没有记录, 不该有进度")
	}
}
