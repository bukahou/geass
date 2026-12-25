package history

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

// 一类里有记录的全部作品各自的观看状态 (ListProgressByType, library 的组合筛选用)。

func listByTypeAPI(t *testing.T, api *API, user *binuuid.ID, mediaType string) (*historyv1.ListProgressByTypeResponse, error) {
	t.Helper()
	req := connect.NewRequest(&historyv1.ListProgressByTypeRequest{MediaType: mediaType})
	if user != nil {
		req.Header().Set(MetadataKeyUserID, user.String())
	}
	resp, err := api.ListProgressByType(context.Background(), req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func Test一类全部进度_每部最近一行_最近播放在前_只算自己与这一类(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	svc := NewService(repo, emptyMediaClient{}, nil)
	api := NewAPI(svc)
	me, other := mustUser(t), mustUser(t)

	if _, err := svc.UpdateProgress(ctx, me, mediatype.Voice, 21, 1, 1000, 1000); err != nil { // 听完
		t.Fatal(err)
	}
	if err := svc.RecordPlay(ctx, me, mediatype.Voice, 22, 1); err != nil { // 只开始播放
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, me, mediatype.Voice, 21, 1, 300, 1000); err != nil { // 21 后来又听了一段
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, other, mediatype.Voice, 23, 1, 10, 1000); err != nil { // 别人的
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, me, mediatype.Anime, 24, 1, 10, 1000); err != nil { // 别的类型
		t.Fatal(err)
	}

	got, err := listByTypeAPI(t, api, &me, mediatype.Voice)
	if err != nil {
		t.Fatal(err)
	}
	if !got.GetTrackable() {
		t.Fatal("音声有进度, trackable 应为 true")
	}
	items := got.GetItems()
	if len(items) != 2 || items[0].GetMediaId() != 21 || items[1].GetMediaId() != 22 {
		t.Fatalf("应是 21 (最近播放)、22 两部, 实际 %+v", items)
	}
	if p := items[0].GetProgress(); p.GetWatchDuration() != 300 || p.GetIsCompleted() {
		t.Errorf("21 应取最近那一行 (300 秒, 没听完), 实际 %+v", p)
	}
	if !items[0].GetPlayedAt().AsTime().After(items[1].GetPlayedAt().AsTime()) {
		t.Errorf("played_at 应给出且 21 晚于 22: %v / %v", items[0].GetPlayedAt(), items[1].GetPlayedAt())
	}

	none, err := listByTypeAPI(t, api, &me, "album")
	if err != nil || none.GetTrackable() || len(none.GetItems()) != 0 {
		t.Fatalf("没有进度的类型应 trackable=false 且空, 实际 %+v %v", none, err)
	}
	if _, err := listByTypeAPI(t, api, nil, mediatype.Voice); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("缺调用者应 unauthenticated, 实际 %v", err)
	}
}

// capRepo 只给出 n 部作品的「最近一行」—— 验上限 (⛔ 超了报错而不是截断)。
type capRepo struct {
	Repository
	n int
}

func (c capRepo) ListLatestPerMedia(_ context.Context, _ binuuid.ID, _ ListFilter, _ *listposition.Row, _, limit int) ([]*History, int64, error) {
	rows := make([]*History, 0, min(c.n, limit))
	for i := 0; i < c.n && i < limit; i++ {
		rows = append(rows, &History{MediaID: int64(i + 1), MediaType: mediatype.Voice})
	}
	return rows, int64(c.n), nil
}

func Test一类全部进度_超过上限报错不截断(t *testing.T) {
	ctx := context.Background()
	me := mustUser(t)
	ok, err := NewService(capRepo{n: maxLatestOfType}, emptyMediaClient{}, nil).ListLatestOfType(ctx, me, mediatype.Voice)
	if err != nil || len(ok) != maxLatestOfType {
		t.Fatalf("恰好上限应全部给出, 实际 %d 条 %v", len(ok), err)
	}
	_, err = NewService(capRepo{n: maxLatestOfType + 1}, emptyMediaClient{}, nil).ListLatestOfType(ctx, me, mediatype.Voice)
	if !errors.Is(err, ErrTooManyProgress) {
		t.Fatalf("超过上限应报 ErrTooManyProgress, 实际 %v", err)
	}
	api := NewAPI(NewService(capRepo{n: maxLatestOfType + 1}, emptyMediaClient{}, nil))
	if _, err := listByTypeAPI(t, api, &me, mediatype.Voice); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("超过上限应 resource_exhausted, 实际 %v", err)
	}
}

// 落库: 窗口函数取「每部最近一行」与库里逐部 ORDER BY played_at DESC, id DESC LIMIT 1 一致; 重复行取最近的; 顺序最近播放在前。
func Test落库_一类全部进度与库里每部最近一行一致(t *testing.T) {
	db := openHistoryWithoutUniqueKey(t) // 下面要造重复行
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	other := newHistoryTestUser(t, db)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	api := NewAPI(svc)
	const v1, v2, v3 = 990401, 990402, 990403

	if _, err := svc.UpdateProgress(ctx, user, mediatype.Voice, v1, 1, 2000, 2000); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, user, mediatype.Voice, v2, 1, 100, 2000); err != nil {
		t.Fatal(err)
	}
	// v2 多一行更早的「听完」重复行: 应取最近播放的那行 (没听完)
	if err := db.Exec(`INSERT INTO history (user_id, media_type, media_id, episode, watch_duration, total_duration,
		progress_percent, is_completed, played_at) VALUES (?, ?, ?, 1, 2000, 2000, 100, 1, NOW() - INTERVAL 1 DAY)`,
		user, mediatype.Voice, v2).Error; err != nil {
		t.Fatal(err)
	}
	// v1 改成更早播放, 让顺序与写入顺序相反 (v2 在前)
	if err := db.Exec(`UPDATE history SET played_at = NOW() - INTERVAL 1 HOUR WHERE user_id = ? AND media_type = ? AND media_id = ?`,
		user, mediatype.Voice, v1).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, other, mediatype.Voice, v3, 1, 10, 2000); err != nil {
		t.Fatal(err)
	}

	got, err := listByTypeAPI(t, api, &user, mediatype.Voice)
	if err != nil {
		t.Fatal(err)
	}
	items := got.GetItems()
	if len(items) != 2 || items[0].GetMediaId() != v2 || items[1].GetMediaId() != v1 {
		t.Fatalf("应是 v2、v1 (最近播放在前; v3 是别人的), 实际 %+v", items)
	}
	for _, it := range items {
		var latest History
		if err := db.Raw(`SELECT * FROM history WHERE user_id = ? AND media_type = ? AND media_id = ?
			ORDER BY played_at DESC, id DESC LIMIT 1`, user, mediatype.Voice, it.GetMediaId()).Scan(&latest).Error; err != nil {
			t.Fatal(err)
		}
		p := it.GetProgress()
		if p.GetWatchDuration() != latest.WatchDuration || p.GetIsCompleted() != latest.IsCompleted ||
			!it.GetPlayedAt().AsTime().Equal(latest.PlayedAt) {
			t.Errorf("%d 与库里最近一行不一致: 返回 %+v @%v, 库里 watch=%d done=%v @%v",
				it.GetMediaId(), p, it.GetPlayedAt().AsTime(), latest.WatchDuration, latest.IsCompleted, latest.PlayedAt)
		}
	}
	if items[0].GetProgress().GetIsCompleted() || !items[1].GetProgress().GetIsCompleted() {
		t.Errorf("v2 应没听完 (重复行里更早的那行听完了也不算), v1 应听完: %+v", items)
	}
}
