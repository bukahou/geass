package history

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 作品页「这一系列」各卷的观看状态 (ListProgressByMedia)。

func listProgressAPI(t *testing.T, api *API, user binuuid.ID, mediaType string, ids ...int64) (*historyv1.ListProgressByMediaResponse, error) {
	t.Helper()
	req := connect.NewRequest(&historyv1.ListProgressByMediaRequest{MediaType: mediaType, MediaIds: ids})
	req.Header().Set(MetadataKeyUserID, user.String())
	resp, err := api.ListProgressByMedia(context.Background(), req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

// 每部取最近播放的那一行; 没有记录的不出现 (⛔ 不补进度 0); 顺序同请求、重复的 id 只出一次; 别人的记录不算。
func Test各卷进度_每部取最近一行且只给有记录的(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	svc := NewService(repo, emptyMediaClient{}, nil)
	api := NewAPI(svc)
	me, other := mustUser(t), mustUser(t)

	if _, err := svc.UpdateProgress(ctx, me, mediatype.UraAnime, 11, 1, 1500, 1600); err != nil { // 看完
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, me, mediatype.UraAnime, 12, 1, 100, 1600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, me, mediatype.UraAnime, 12, 1, 700, 1600); err != nil { // 同一卷后来的进度
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, other, mediatype.UraAnime, 13, 1, 50, 1600); err != nil { // 别人看的
		t.Fatal(err)
	}

	got, err := listProgressAPI(t, api, me, mediatype.UraAnime, 13, 12, 11, 12, 14)
	if err != nil {
		t.Fatal(err)
	}
	if !got.GetTrackable() {
		t.Fatal("里番有进度, trackable 应为 true")
	}
	items := got.GetItems()
	if len(items) != 2 || items[0].GetMediaId() != 12 || items[1].GetMediaId() != 11 {
		t.Fatalf("应只有 12、11 两卷 (顺序同请求, 重复的只出一次; 13 是别人的、14 没看过), 实际 %+v", items)
	}
	if p := items[0].GetProgress(); p.GetWatchDuration() != 700 || p.GetIsCompleted() || p.GetRemainingSeconds() != 900 {
		t.Errorf("12 应取最近的那次进度 (700 秒, 没看完, 剩 900), 实际 %+v", p)
	}
	if p := items[1].GetProgress(); !p.GetIsCompleted() || p.GetEpisode() != 1 {
		t.Errorf("11 应是看完的第 1 集, 实际 %+v", p)
	}
}

// 没有进度的类型照实回答 (trackable=false), 不报错; 个数超限、id 不合法 → invalid_argument; 空 = 空结果。
func Test各卷进度_边界(t *testing.T) {
	api := NewAPI(NewService(newMemRepo(), emptyMediaClient{}, nil))
	me := mustUser(t)

	got, err := listProgressAPI(t, api, me, "album", 1)
	if err != nil || got.GetTrackable() || len(got.GetItems()) != 0 {
		t.Errorf("专辑没有进度: 应 trackable=false 且不报错, 实际 %+v %v", got, err)
	}
	got, err = listProgressAPI(t, api, me, mediatype.UraAnime)
	if err != nil || !got.GetTrackable() || len(got.GetItems()) != 0 {
		t.Errorf("不给 id: 应是空结果, 实际 %+v %v", got, err)
	}
	many := make([]int64, listProgressMax+1)
	for i := range many {
		many[i] = int64(i + 1)
	}
	if _, err := listProgressAPI(t, api, me, mediatype.UraAnime, many...); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("超过 %d 个应 invalid_argument, 实际 %v", listProgressMax, err)
	}
	if _, err := listProgressAPI(t, api, me, mediatype.UraAnime, 1, 0); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("id 为 0 应 invalid_argument, 实际 %v", err)
	}
}

func mustUser(t *testing.T) binuuid.ID {
	t.Helper()
	id, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	return id
}
