package history

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"gorm.io/gorm"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 落库测试: 作品页按集取进度 (GetProgress + include_episodes)。
// 期望值从库里的 history 行另算 (每集取 played_at 最近的那行), 与接口返回逐集比对 ——
// 只拿接口自己的输出互相比, 验不到 SQL 条件写错或每集取错了行。

// expectedEpisodes 直接查库: 这个用户这部作品每一集最近播放的那一行。
func expectedEpisodes(t *testing.T, db *gorm.DB, user binuuid.ID, mediaType string, mediaID int64) map[int32]History {
	t.Helper()
	var rows []History
	if err := db.Raw(`SELECT * FROM history WHERE user_id = ? AND media_type = ? AND media_id = ?
		ORDER BY played_at DESC, id DESC`, user, mediaType, mediaID).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := map[int32]History{}
	for _, r := range rows {
		if _, ok := out[r.Episode]; !ok {
			out[r.Episode] = r
		}
	}
	return out
}

func getProgressAPI(t *testing.T, api *API, user binuuid.ID, mediaType string, mediaID int64, include bool) *historyv1.GetProgressResponse {
	t.Helper()
	req := connect.NewRequest(&historyv1.GetProgressRequest{MediaType: mediaType, MediaId: mediaID, IncludeEpisodes: include})
	req.Header().Set(MetadataKeyUserID, user.String())
	resp, err := api.GetProgress(context.Background(), req)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	return resp.Msg
}

func Test落库_作品页各集进度与库里逐集一致(t *testing.T) {
	db := openHistoryTestDB(t)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	other := newHistoryTestUser(t, db)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	api := NewAPI(svc)
	const animeID = 990101

	report := func(u string, ep, watch, total int32) {
		t.Helper()
		uid := user
		if u == "other" {
			uid = other
		}
		if _, err := svc.UpdateProgress(ctx, uid, MediaTypeAnime, animeID, ep, watch, total); err != nil {
			t.Fatal(err)
		}
	}
	report("me", 1, 1380, 1440) // 95.8% ⇒ 看完, 剩 60 秒
	report("me", 2, 600, 1440)  // 没看完, 剩 840 秒
	if err := svc.RecordPlay(ctx, user, MediaTypeAnime, animeID, 3); err != nil { // 只开始播放: 时长未知
		t.Fatal(err)
	}
	report("me", 5, 1500, 1440) // 位置越过时长: 剩 0 秒
	report("me", 6, 100, 0)     // 时长未知: 不给剩余
	report("other", 4, 10, 1440)
	// 第 2 集多一行更早的重复行 (并发写出过重复行的情形): 应取最近播放的那行
	if err := db.Exec(`INSERT INTO history (user_id, media_type, media_id, episode, watch_duration, total_duration,
		progress_percent, is_completed, played_at) VALUES (?, ?, ?, 2, 1440, 1440, 100, 1, NOW() - INTERVAL 1 DAY)`,
		user, MediaTypeAnime, animeID).Error; err != nil {
		t.Fatal(err)
	}
	// 第 6 集最后上报 ⇒ 作品级进度是第 6 集; 把它固定成最近的, 不依赖同一秒内的写入顺序
	if err := db.Model(&History{}).Where("user_id = ? AND episode = 6", user).
		Update("played_at", gorm.Expr("NOW() + INTERVAL 1 MINUTE")).Error; err != nil {
		t.Fatal(err)
	}

	got := getProgressAPI(t, api, user, MediaTypeAnime, animeID, true)
	want := expectedEpisodes(t, db, user, MediaTypeAnime, animeID)

	if len(got.GetEpisodes()) != len(want) {
		t.Fatalf("应有 %d 集 (库里有记录的集), 实际 %d: %+v", len(want), len(got.GetEpisodes()), got.GetEpisodes())
	}
	prev := int32(0)
	for _, e := range got.GetEpisodes() {
		if e.GetEpisode() <= prev {
			t.Errorf("各集应按集号升序且每集一条, 第 %d 集出现在第 %d 集之后", e.GetEpisode(), prev)
		}
		prev = e.GetEpisode()
		w, ok := want[e.GetEpisode()]
		if !ok {
			t.Errorf("第 %d 集库里没有记录却返回了 (别人的行或编出来的)", e.GetEpisode())
			continue
		}
		if e.GetWatchDuration() != w.WatchDuration || e.GetTotalDuration() != w.TotalDuration ||
			e.GetIsCompleted() != w.IsCompleted || e.GetProgressPercent() != w.ProgressPercent {
			t.Errorf("第 %d 集与库里不一致: 返回 watch=%d total=%d pct=%v done=%v, 库里 watch=%d total=%d pct=%v done=%v",
				e.GetEpisode(), e.GetWatchDuration(), e.GetTotalDuration(), e.GetProgressPercent(), e.GetIsCompleted(),
				w.WatchDuration, w.TotalDuration, w.ProgressPercent, w.IsCompleted)
		}
	}

	byEp := map[int32]*historyv1.EpisodeProgress{}
	for _, e := range got.GetEpisodes() {
		byEp[e.GetEpisode()] = e
	}
	if byEp[4] != nil {
		t.Errorf("第 4 集只有别的用户看过, 不该出现")
	}
	if e := byEp[2]; e == nil || e.GetWatchDuration() != 600 || e.GetIsCompleted() {
		t.Errorf("第 2 集应取最近的那行 (600 秒, 没看完), 实际 %+v", e)
	}
	// 剩余秒数 = 时长 − 位置 (不小于 0); 时长未知不给
	wantRemaining := map[int32]*int32{1: ptr32(60), 2: ptr32(840), 3: nil, 5: ptr32(0), 6: nil}
	for ep, wr := range wantRemaining {
		e := byEp[ep]
		if e == nil {
			t.Errorf("第 %d 集应有记录", ep)
			continue
		}
		switch {
		case wr == nil && e.RemainingSeconds != nil:
			t.Errorf("第 %d 集时长未知, 不该给剩余秒数, 实际 %d", ep, e.GetRemainingSeconds())
		case wr != nil && (e.RemainingSeconds == nil || e.GetRemainingSeconds() != *wr):
			t.Errorf("第 %d 集剩余应为 %d 秒, 实际 %v", ep, *wr, e.RemainingSeconds)
		}
	}
	if !byEp[1].GetIsCompleted() {
		t.Errorf("第 1 集 95.8%% 应算看完")
	}

	// 作品级进度 = 最近播放的那一集 (第 6 集, 时长未知 ⇒ 没有剩余秒数)
	if it := got.GetItem(); it == nil || it.GetEpisode() != 6 || it.RemainingSeconds != nil {
		t.Errorf("作品级进度应是第 6 集且不带剩余秒数, 实际 %+v", it)
	}

	// 不要各集时 episodes 为空, 作品级进度不变
	plain := getProgressAPI(t, api, user, MediaTypeAnime, animeID, false)
	if len(plain.GetEpisodes()) != 0 {
		t.Errorf("没要 include_episodes 不该带各集, 实际 %d 条", len(plain.GetEpisodes()))
	}
	if plain.GetItem().GetEpisode() != 6 {
		t.Errorf("作品级进度应与带各集时相同 (第 6 集), 实际第 %d 集", plain.GetItem().GetEpisode())
	}
}

func Test落库_续播那一集的剩余秒数(t *testing.T) {
	db := openHistoryTestDB(t)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	api := NewAPI(svc)
	const movieID = 990102

	if _, err := svc.UpdateProgress(ctx, user, MediaTypeMovie, movieID, 1, 3000, 7200); err != nil {
		t.Fatal(err)
	}
	got := getProgressAPI(t, api, user, MediaTypeMovie, movieID, true)
	it := got.GetItem()
	if it == nil || it.RemainingSeconds == nil || it.GetRemainingSeconds() != 4200 {
		t.Fatalf("续播那一集剩余应为 7200−3000=4200 秒, 实际 %+v", it)
	}
	if len(got.GetEpisodes()) != 1 || got.GetEpisodes()[0].GetRemainingSeconds() != 4200 {
		t.Errorf("单集资源各集里应只有第 1 集且剩余 4200 秒, 实际 %+v", got.GetEpisodes())
	}

	// 没看过: item 缺失、各集为空 (⛔ 不补进度 0)
	none := getProgressAPI(t, api, user, MediaTypeMovie, movieID+1, true)
	if none.GetItem() != nil || len(none.GetEpisodes()) != 0 || !none.GetTrackable() {
		t.Errorf("没看过应 item 缺失、各集为空、trackable=true, 实际 %+v", none)
	}
}

func ptr32(v int32) *int32 { return &v }
