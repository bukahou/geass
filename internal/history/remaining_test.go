package history

import "testing"

// 剩余秒数 = 时长 − 位置 (不小于 0); 时长未知 (≤ 0) 时算不出来, ⛔ 不按 0 给。
func Test剩余秒数_边界(t *testing.T) {
	for _, c := range []struct {
		name         string
		watch, total int32
		want         int32
		ok           bool
	}{
		{"看到一半", 600, 1440, 840, true},
		{"看完", 1440, 1440, 0, true},
		{"位置越过时长", 1500, 1440, 0, true},
		{"时长未知", 100, 0, 0, false},
		{"时长为负", 100, -1, 0, false},
		{"刚开始播放", 0, 0, 0, false},
	} {
		got, ok := (&History{WatchDuration: c.watch, TotalDuration: c.total}).RemainingSeconds()
		if ok != c.ok || got != c.want {
			t.Errorf("%s: 期望 (%d, %v), 实际 (%d, %v)", c.name, c.want, c.ok, got, ok)
		}
	}
}

// HistoryItem 也带剩余秒数 (列表与作品级进度同一个算法); 时长未知时不设。
func Test剩余秒数_进proto(t *testing.T) {
	it := historyViewToProto(&HistoryView{History: &History{WatchDuration: 30, TotalDuration: 90}})
	if it.RemainingSeconds == nil || it.GetRemainingSeconds() != 60 {
		t.Errorf("应为 60, 实际 %v", it.RemainingSeconds)
	}
	it = historyViewToProto(&HistoryView{History: &History{WatchDuration: 30}})
	if it.RemainingSeconds != nil {
		t.Errorf("时长未知不该设, 实际 %d", it.GetRemainingSeconds())
	}
	eps := episodeProgressToProto([]*History{{Episode: 3, WatchDuration: 5, TotalDuration: -2}})
	if len(eps) != 1 || eps[0].GetTotalDuration() != 0 || eps[0].RemainingSeconds != nil {
		t.Errorf("负的时长按未知处理 (total=0、不设剩余), 实际 %+v", eps)
	}
}
