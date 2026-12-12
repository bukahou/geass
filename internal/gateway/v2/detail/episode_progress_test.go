package detail

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

type fakeAnimeDetail struct {
	animev1connect.AnimeServiceClient
	eps int32
}

func (f fakeAnimeDetail) GetByID(_ context.Context, req *connect.Request[animev1.GetByIDRequest]) (*connect.Response[animev1.GetByIDResponse], error) {
	views := make([]*animev1.EpisodeView, 0, f.eps)
	for n := int32(1); n <= f.eps; n++ {
		views = append(views, &animev1.EpisodeView{Episode: &animev1.Episode{EpisodeNum: n}, Url: "https://example.invalid/ep.m3u8"})
	}
	return connect.NewResponse(&animev1.GetByIDResponse{Detail: &animev1.AnimeDetail{
		Anime: &animev1.Anime{Id: req.Msg.GetId(), TitleCn: "测试"}, Episodes: views,
	}}), nil
}

// episodeHistory 模拟 history: 各集只在 include_episodes 时给 (与真实服务一致) —— 网关忘了要, 就拿不到。
type episodeHistory struct {
	historyv1connect.HistoryServiceClient
	item     *historyv1.HistoryItem
	episodes []*historyv1.EpisodeProgress
}

func (f episodeHistory) GetProgress(_ context.Context, req *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	resp := &historyv1.GetProgressResponse{Item: f.item, Trackable: true}
	if req.Msg.GetIncludeEpisodes() {
		resp.Episodes = f.episodes
	}
	return connect.NewResponse(resp), nil
}

func i32(v int32) *int32 { return &v }

// 作品页每一集的观看状态: 有记录的集原样挂上 (看完与剩余秒数取 history 算好的, 网关不重算),
// 没有记录的集不挂 (⛔ 不补进度 0); 续播那一集的剩余秒数进 myState。
func Test详情_各集观看状态与剩余秒数(t *testing.T) {
	hist := episodeHistory{
		item: &historyv1.HistoryItem{Episode: 2, WatchDuration: 600, TotalDuration: 1440, ProgressPercent: 41.67, RemainingSeconds: i32(840)},
		episodes: []*historyv1.EpisodeProgress{
			// 第 1 集: 89.9% 但 history 判为看完 —— 网关若按百分比自己重算就会对不上
			{Episode: 1, WatchDuration: 1295, TotalDuration: 1440, ProgressPercent: 89.9, IsCompleted: true, RemainingSeconds: i32(145)},
			{Episode: 2, WatchDuration: 600, TotalDuration: 1440, ProgressPercent: 41.67, RemainingSeconds: i32(840)},
			// 第 4 集时长未知: 没有剩余秒数
			{Episode: 4, WatchDuration: 30, ProgressPercent: 0},
			// 第 9 集详情里没有 (已下架等): 不出现
			{Episode: 9, WatchDuration: 1, TotalDuration: 10, ProgressPercent: 10, RemainingSeconds: i32(9)},
		},
	}
	h := &Handler{media: &client.MediaClients{Anime: fakeAnimeDetail{eps: 4}}, history: hist}

	resp, err := h.GetMediaDetail(loggedIn(), api.GetMediaDetailRequestObject{MediaType: api.MediaTypeAnime, Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	d := api.MediaDetail(resp.(api.GetMediaDetail200JSONResponse))
	if len(d.Episodes) != 4 {
		t.Fatalf("应有 4 集, 实际 %d", len(d.Episodes))
	}
	p := map[int]*api.EpisodeProgress{}
	for _, e := range d.Episodes {
		p[e.Num] = e.MyProgress
	}
	if e := p[1]; e == nil || !e.IsCompleted || e.WatchedSeconds != 1295 || e.RemainingSeconds == nil || *e.RemainingSeconds != 145 {
		t.Errorf("第 1 集应看完、1295 秒、剩 145 秒, 实际 %+v", e)
	}
	if e := p[2]; e == nil || e.IsCompleted || e.WatchedSeconds != 600 || e.ProgressPercent != 41.67 || e.RemainingSeconds == nil || *e.RemainingSeconds != 840 {
		t.Errorf("第 2 集应 600 秒 41.67%% 剩 840 秒, 实际 %+v", e)
	}
	if p[3] != nil {
		t.Errorf("第 3 集没有记录, 不该带 myProgress, 实际 %+v", p[3])
	}
	if e := p[4]; e == nil || e.RemainingSeconds != nil {
		t.Errorf("第 4 集有记录但时长未知: 应带 myProgress 且没有剩余秒数, 实际 %+v", e)
	}

	s := d.MyState
	if s == nil || s.RemainingSeconds == nil || *s.RemainingSeconds != 840 || s.Episode == nil || *s.Episode != 2 {
		t.Errorf("myState 应是续播第 2 集、剩 840 秒, 实际 %+v", s)
	}

	// 访客: 不查进度, 每一集都不带
	h.history = panicHistory{t: t}
	resp, err = h.GetMediaDetail(context.Background(), api.GetMediaDetailRequestObject{MediaType: api.MediaTypeAnime, Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range api.MediaDetail(resp.(api.GetMediaDetail200JSONResponse)).Episodes {
		if e.MyProgress != nil {
			t.Errorf("访客的第 %d 集不该带 myProgress", e.Num)
		}
	}
}

// 续播那一集时长未知: myState 不带 remainingSeconds (⛔ 不编 0)。
func Test详情_续播那一集时长未知不给剩余(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Anime: fakeAnimeDetail{eps: 1}}, history: episodeHistory{
		item: &historyv1.HistoryItem{Episode: 1, WatchDuration: 30},
	}}
	resp, err := h.GetMediaDetail(loggedIn(), api.GetMediaDetailRequestObject{MediaType: api.MediaTypeAnime, Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	s := api.MediaDetail(resp.(api.GetMediaDetail200JSONResponse)).MyState
	if s == nil || s.WatchedSeconds == nil || s.RemainingSeconds != nil {
		t.Errorf("应有续播位置而没有剩余秒数, 实际 %+v", s)
	}
}
