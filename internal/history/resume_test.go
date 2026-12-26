package history

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 从哪一集哪一秒接着放 (ResumePoint 与各集的 resume_seconds)。

func progressOf(t *testing.T, api *API, user binuuid.ID, mediaType string, id int64) *historyv1.GetProgressResponse {
	t.Helper()
	req := connect.NewRequest(&historyv1.GetProgressRequest{MediaType: mediaType, MediaId: id, IncludeEpisodes: true})
	req.Header().Set(MetadataKeyUserID, user.String())
	resp, err := api.GetProgress(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return resp.Msg
}

func Test从哪接着放(t *testing.T) {
	ctx := context.Background()
	type watch struct {
		episode, seconds, total int32 // total = 0: 只上报了开始播放 (还没有位置)
	}
	for _, c := range []struct {
		name            string
		mediaType       string
		watched         []watch
		episode, second int32
	}{
		{"没看过 → 从头", mediatype.Anime, nil, 0, 0},
		{"单集看了一点", mediatype.Movie, []watch{{1, 600, 7200}}, 1, 600},
		{"单集看完 → 从头", mediatype.Movie, []watch{{1, 7100, 7200}}, 0, 0},
		{"多集看到第 3 集一半", mediatype.Anime, []watch{{1, 1400, 1440}, {3, 500, 1440}}, 3, 500},
		{"刚换到第 3 集还没有位置", mediatype.Anime, []watch{{2, 1400, 1440}, {3, 0, 0}}, 3, 0},
		{"最近看的那集看完了 → 从头", mediatype.Anime, []watch{{2, 300, 1440}, {3, 1440, 1440}}, 0, 0},
		{"看完后倒回去看第 1 集", mediatype.Anime, []watch{{5, 1440, 1440}, {1, 200, 1440}}, 1, 200},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc := NewService(newMemRepo(), emptyMediaClient{}, nil)
			api, me := NewAPI(svc), mustUser(t)
			for _, w := range c.watched {
				var err error
				if w.total == 0 {
					err = svc.RecordPlay(ctx, me, c.mediaType, 7, w.episode)
				} else {
					_, err = svc.UpdateProgress(ctx, me, c.mediaType, 7, w.episode, w.seconds, w.total)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			r := progressOf(t, api, me, c.mediaType, 7).GetResume()
			if r == nil {
				t.Fatal("取到了进度就一定要给 resume")
			}
			if r.GetEpisode() != c.episode || r.GetSeconds() != c.second {
				t.Errorf("应从第 %d 集 %d 秒开始, 实际第 %d 集 %d 秒", c.episode, c.second, r.GetEpisode(), r.GetSeconds())
			}
		})
	}
}

// 没有进度的类型不给 resume —— ⛔ 不给一个「从头」让调用方以为可以上报。
func Test从哪接着放_没有进度的类型不给(t *testing.T) {
	api := NewAPI(NewService(newMemRepo(), emptyMediaClient{}, nil))
	if r := progressOf(t, api, mustUser(t), mediatype.Album, 1).GetResume(); r != nil {
		t.Errorf("专辑没有进度, 不该给 resume, 实际 %+v", r)
	}
}

// 各集的 resume_seconds 总是设上 (0 也设): 不设的意思是「对方是旧版本」。
func Test各集从第几秒接着放(t *testing.T) {
	eps := episodeProgressToProto([]*History{
		{Episode: 1, WatchDuration: 1400, TotalDuration: 1440, IsCompleted: true},
		{Episode: 2, WatchDuration: 300, TotalDuration: 1440},
		{Episode: 3},
		{Episode: 4, WatchDuration: -5},
	})
	for i, want := range []int32{0, 300, 0, 0} {
		if eps[i].ResumeSeconds == nil || eps[i].GetResumeSeconds() != want {
			t.Errorf("第 %d 集应从 %d 秒开始, 实际 %v", i+1, want, eps[i].ResumeSeconds)
		}
	}
}

func Test会记历史的类型_与白名单同一份(t *testing.T) {
	resp, err := NewAPI(NewService(newMemRepo(), emptyMediaClient{}, nil)).
		ListRecordedTypes(context.Background(), connect.NewRequest(&historyv1.ListRecordedTypesRequest{}))
	if err != nil {
		t.Fatal(err) // ⚠️ 没带调用者: 这条规则与人无关, 访客也要答得出来
	}
	got := resp.Msg.GetMediaTypes()
	if len(got) != len(validMediaTypes) || !slices.IsSorted(got) {
		t.Fatalf("应是白名单里的 %d 类、按名字排好, 实际 %v", len(validMediaTypes), got)
	}
	for _, mt := range got {
		if !IsValidMediaType(mt) {
			t.Errorf("%s 不记历史, 不该出现", mt)
		}
	}
}

// 上报之后答的「下次从第几秒放」与再取一次这一集的进度给的是同一个数: 没看完 = 报的位置, 看完 = 0。
func Test从哪接着放_上报的回答(t *testing.T) {
	svc := NewService(newMemRepo(), emptyMediaClient{}, nil)
	api := NewAPI(svc)
	ctx, user := context.Background(), uid(t)
	for watched, want := range map[int32]int32{0: 0, 600: 600, 1400: 0} {
		req := connect.NewRequest(&historyv1.UpdateProgressRequest{MediaType: mediatype.Anime, MediaId: 5, Episode: 2, WatchDuration: watched, TotalDuration: 1440})
		req.Header().Set(MetadataKeyUserID, user.String())
		resp, err := api.UpdateProgress(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Msg.ResumeSeconds == nil || resp.Msg.GetResumeSeconds() != want {
			t.Errorf("报到 %d 秒: 应答 %d, 实际 %v", watched, want, resp.Msg.ResumeSeconds)
		}
	}
}
