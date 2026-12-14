package detail

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ===== 里番作品页「选卷」: 各卷带我的观看状态 =====

// volumeSeriesUra 同一系列三卷 (21 本卷 / 22 / 23)。
type volumeSeriesUra struct{ fakeUraAnimeClient }

func (volumeSeriesUra) ListBySeries(context.Context, *connect.Request[uraanimev1.ListBySeriesRequest]) (*connect.Response[uraanimev1.ListBySeriesResponse], error) {
	return connect.NewResponse(&uraanimev1.ListBySeriesResponse{Page: &uraanimev1.Page{Items: []*uraanimev1.UraAnime{
		{Id: 21, Series: "系列"}, {Id: 22, Series: "系列"}, {Id: 23, Series: "系列"},
	}}}), nil
}

// volumeHistory 模拟 history 的 ListProgressByMedia: 只给有记录的卷; 记下被问到的类型与 id。
// GetProgress 照常回答 (作品级进度), 这样 myState 不降级。
type volumeHistory struct {
	historyv1connect.HistoryServiceClient
	byID  map[int64]*historyv1.EpisodeProgress
	err   error
	asked *historyv1.ListProgressByMediaRequest
}

func (f *volumeHistory) GetProgress(context.Context, *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	return connect.NewResponse(&historyv1.GetProgressResponse{Trackable: true}), nil
}

func (f *volumeHistory) ListProgressByMedia(_ context.Context, req *connect.Request[historyv1.ListProgressByMediaRequest]) (*connect.Response[historyv1.ListProgressByMediaResponse], error) {
	f.asked = req.Msg
	if f.err != nil {
		return nil, f.err
	}
	var items []*historyv1.MediaProgress
	for _, id := range req.Msg.GetMediaIds() {
		if p, ok := f.byID[id]; ok {
			items = append(items, &historyv1.MediaProgress{MediaId: id, Progress: p})
		}
	}
	return connect.NewResponse(&historyv1.ListProgressByMediaResponse{Items: items, Trackable: true}), nil
}

func uraVolumeHandler(hist *volumeHistory) *Handler {
	return &Handler{
		media: &client.MediaClients{UraAnime: volumeSeriesUra{fakeUraAnimeClient{detail: &uraanimev1.UraAnimeDetail{
			UraAnime: &uraanimev1.UraAnime{Id: 21, Series: "系列"}}}}},
		history: hist,
	}
}

func detailOf(t *testing.T, h *Handler, ctx context.Context, mt api.MediaType, id int64) api.MediaDetail {
	t.Helper()
	resp, err := h.GetMediaDetail(ctx, api.GetMediaDetailRequestObject{MediaType: mt, Id: id})
	if err != nil {
		t.Fatal(err)
	}
	return api.MediaDetail(resp.(api.GetMediaDetail200JSONResponse))
}

// 有记录的卷挂上观看状态 (原样取 history 算好的: 看完、位置、百分比、剩余), 没有记录的卷不挂 (⛔ 不补进度 0);
// 一次批量问齐各卷, 类型是下游的写法 (ura_anime)。
func Test选卷_各卷带观看状态(t *testing.T) {
	hist := &volumeHistory{byID: map[int64]*historyv1.EpisodeProgress{
		21: {Episode: 1, WatchDuration: 1500, TotalDuration: 1600, ProgressPercent: 93.75, IsCompleted: true, RemainingSeconds: i32(100)},
		23: {Episode: 1, WatchDuration: 300, ProgressPercent: 18.75},
	}}
	d := detailOf(t, uraVolumeHandler(hist), shared.WithPermissionSet(loggedIn(), "content:adult"), api.MediaTypeUraanime, 21)
	if d.Volumes == nil || len(*d.Volumes) != 3 {
		t.Fatalf("应有 3 卷, 实际 %+v", d.Volumes)
	}
	if hist.asked == nil || hist.asked.GetMediaType() != "ura_anime" || !slices.Equal(hist.asked.GetMediaIds(), []int64{21, 22, 23}) {
		t.Fatalf("应一次问齐三卷 (ura_anime 21 22 23), 实际 %+v", hist.asked)
	}
	v := *d.Volumes
	if p := v[0].MyProgress; p == nil || !p.IsCompleted || p.WatchedSeconds != 1500 || p.ProgressPercent != 93.75 ||
		p.RemainingSeconds == nil || *p.RemainingSeconds != 100 {
		t.Errorf("21 卷应是看完 (1500 秒, 93.75%%, 剩 100), 实际 %+v", p)
	}
	if v[1].MyProgress != nil {
		t.Errorf("22 卷没有记录, 不该挂观看状态, 实际 %+v", v[1].MyProgress)
	}
	if p := v[2].MyProgress; p == nil || p.IsCompleted || p.WatchedSeconds != 300 || p.RemainingSeconds != nil {
		t.Errorf("23 卷应是看到 300 秒、没看完、时长未知不给剩余, 实际 %+v", p)
	}
}

// 访客不查 (各卷都不带); 取不到时各卷都不带、作品页照常返回 (降级)。
func Test选卷_访客与取不到时不带(t *testing.T) {
	hist := &volumeHistory{byID: map[int64]*historyv1.EpisodeProgress{21: {Episode: 1, IsCompleted: true}}}
	d := detailOf(t, uraVolumeHandler(hist), shared.WithPermissionSet(context.Background(), "content:adult"), api.MediaTypeUraanime, 21)
	if hist.asked != nil {
		t.Errorf("访客不该查各卷的观看状态, 实际问了 %+v", hist.asked)
	}
	for _, c := range *d.Volumes {
		if c.MyProgress != nil {
			t.Errorf("访客的各卷不该带观看状态: %+v", c)
		}
	}

	down := &volumeHistory{err: connect.NewError(connect.CodeUnavailable, nil)}
	d = detailOf(t, uraVolumeHandler(down), shared.WithPermissionSet(loggedIn(), "content:adult"), api.MediaTypeUraanime, 21)
	if down.asked == nil {
		t.Fatal("对照: 登录时应去查")
	}
	if d.Volumes == nil || len(*d.Volumes) != 3 {
		t.Fatalf("取不到观看状态时各卷照常给, 实际 %+v", d.Volumes)
	}
	for _, c := range *d.Volumes {
		if c.MyProgress != nil {
			t.Errorf("取不到时不该带观看状态: %+v", c)
		}
	}
}

// 3D 的「这一系列」不带观看状态 (只有里番按卷选集)。
type volumeSeriesThreed struct{ clickThreed }

func (volumeSeriesThreed) ListBySeries(context.Context, *connect.Request[threedv1.ListBySeriesRequest]) (*connect.Response[threedv1.ListBySeriesResponse], error) {
	return connect.NewResponse(&threedv1.ListBySeriesResponse{Page: &threedv1.Page{Items: []*threedv1.Threed{{Id: 1}, {Id: 2}}}}), nil
}

func Test选卷_3D各集不带观看状态(t *testing.T) {
	hist := &volumeHistory{byID: map[int64]*historyv1.EpisodeProgress{1: {Episode: 1, IsCompleted: true}}}
	h := &Handler{media: &client.MediaClients{Threed: volumeSeriesThreed{}}, history: hist}
	d := detailOf(t, h, shared.WithPermissionSet(loggedIn(), "content:adult"), api.MediaTypeThreed, 1)
	if d.Volumes == nil || len(*d.Volumes) != 2 {
		t.Fatalf("对照: 3D 应有 2 集同系列, 实际 %+v", d.Volumes)
	}
	if hist.asked != nil {
		t.Errorf("3D 不该查各卷的观看状态, 实际问了 %+v", hist.asked)
	}
}

// 作品页「同一系列 · N 集」的量词按这一集的库: 音声「集」、喊麦「首」(shared.WorkMeasureWord);
// 没有同一系列 (单篇) 时与 volumes 一起省略; 里番 / 3D 的各卷不给。
func Test选卷_音声同一系列的量词按库(t *testing.T) {
	adult := shared.WithPermissionSet(context.Background(), "content:adult")
	for vt, want := range map[string]string{"audio_drama": "集", "hanmai": "首"} {
		h := &Handler{media: &client.MediaClients{Voice: fakeVoiceClient{detail: &voicev1.VoiceDetail{
			Voice: &voicev1.Voice{Id: 6, Title: "（上）", Series: "性感妈妈", Studio: "小苮儿", EpisodeNo: 1, VoiceType: vt}}}}}
		d := detailOf(t, h, adult, api.MediaTypeVoice, 6)
		if d.Volumes == nil || len(*d.Volumes) != 2 {
			t.Fatalf("%s: 对照: 应有同一系列两集, 实际 %+v", vt, d.Volumes)
		}
		if d.VolumesMeasureWord == nil || *d.VolumesMeasureWord != want {
			t.Errorf("%s: 同一系列的量词应是 %q, 实际 %v", vt, want, d.VolumesMeasureWord)
		}
	}

	single := &Handler{media: &client.MediaClients{Voice: fakeVoiceClient{detail: &voicev1.VoiceDetail{
		Voice: &voicev1.Voice{Id: 9, Title: "单篇", VoiceType: "hanmai"}}}}}
	if d := detailOf(t, single, adult, api.MediaTypeVoice, 9); d.Volumes != nil || d.VolumesMeasureWord != nil {
		t.Errorf("单篇不该有 volumes 与量词, 实际 %+v / %v", d.Volumes, d.VolumesMeasureWord)
	}
	if d := detailOf(t, uraVolumeHandler(&volumeHistory{}), adult, api.MediaTypeUraanime, 21); d.Volumes == nil || d.VolumesMeasureWord != nil {
		t.Errorf("里番: 对照 volumes 应有, 量词不给; 实际 volumes=%v 量词=%v", d.Volumes != nil, d.VolumesMeasureWord)
	}
}
