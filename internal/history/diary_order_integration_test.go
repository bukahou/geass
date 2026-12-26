package history

import (
	"context"
	"slices"
	"testing"
	"time"
)

// 同一秒开始看的几部: 先后固定 (按类型、作品 id), 每次打开都一样。
// 只按开始时间排的话, 这几部的先后由库决定, 换一次查询就可能变。
func Test落库_日记同一时刻的几部先后固定(t *testing.T) {
	db := openHistoryTestDB(t)
	me := newHistoryTestUser(t, db)
	store := NewWatchLogStore(db)
	at := time.Date(2026, 11, 3, 21, 0, 0, 0, time.FixedZone("JST", 9*3600))
	// 写入先后与期望的先后不同; 最后一部更晚开始, 应排在最前
	for i, id := range []int64{990507, 990502, 990509, 990501, 990505, 990508, 990503, 990506, 990504, 990510} {
		w := &WatchLog{UserID: me, MediaType: "anime", MediaID: id, Episode: 1, StartedAt: at, Seconds: 60}
		if i%2 == 1 {
			w.MediaType = "drama"
		}
		if id == 990510 {
			w.StartedAt = at.Add(time.Minute)
		}
		if err := db.Create(w).Error; err != nil {
			t.Fatal(err)
		}
	}
	entries, err := store.EntriesInRange(context.Background(), me, "2026-11-01", "2026-11-30", "+09:00", nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, e := range entries {
		got = append(got, e.MediaID)
	}
	want := []int64{990510, 990503, 990504, 990505, 990507, 990509, 990501, 990502, 990506, 990508}
	if !slices.Equal(got, want) {
		t.Fatalf("应是 %v (最晚开始的在前, 同一秒的按类型再按 id), 实际 %v", want, got)
	}
}
