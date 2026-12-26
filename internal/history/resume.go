package history

import historyv1 "github.com/bukahou/geass/gen/history/v1"

// 「从哪接着放」的规则只在这里: 作品级 (点「播放」) 与各集级 (再放这一集) 共用同一个判据。

// ResumeSeconds 再放这一集时从第几秒开始: 没看完 = 看到的位置, 看完了 = 0 (从头)。
func (h *History) ResumeSeconds() int32 {
	if h.IsCompleted {
		return 0
	}
	return max(h.WatchDuration, 0)
}

// resumePointOf 点「播放」时从哪开始; latest = 最近播放的那一集, 没看过为 nil。
//
// 没看完 → 那一集 (刚换到这一集还没有位置时从它的开头); 看完了或没看过 → 从头。
// ⭐ 从头用 episode = 0 表示: 第一集是几号由选集决定, 本服务不知道, 由网关换成实际的集号。
func resumePointOf(latest *History) *historyv1.ResumePoint {
	if latest == nil || latest.IsCompleted {
		return &historyv1.ResumePoint{}
	}
	return &historyv1.ResumePoint{Episode: latest.Episode, Seconds: latest.ResumeSeconds()}
}
