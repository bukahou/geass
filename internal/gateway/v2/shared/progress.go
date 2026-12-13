package shared

import (
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// EpisodeProgressOf history 的一集进度 → 契约 (作品页各集 / 各卷卡片的 myProgress、音声组合筛选各行的 myProgress 同一个形状)。
// 只做形状映射: 是否看完、剩余秒数都是 history 算好的, ⛔ 这里不重算; 时长未知时下游不设剩余, 这里照样省略。
func EpisodeProgressOf(p *historyv1.EpisodeProgress) *api.EpisodeProgress {
	mp := &api.EpisodeProgress{
		IsCompleted:     p.GetIsCompleted(),
		WatchedSeconds:  int(p.GetWatchDuration()),
		ProgressPercent: p.GetProgressPercent(),
	}
	if p.RemainingSeconds != nil {
		v := int(p.GetRemainingSeconds())
		mp.RemainingSeconds = &v
	}
	return mp
}
