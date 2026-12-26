package shared

import (
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// EpisodeProgressOf history 的一集进度 → 契约 (作品页各集 / 各卷卡片的 myProgress、音声组合筛选各行的 myProgress 同一个形状)。
// 只做形状映射: 是否看完、剩余秒数、从第几秒接着放都是 history 算好的, ⛔ 这里不重算; 时长未知时下游不设剩余, 这里照样省略。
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
	// ⛔ 不设时不补 0: 那是没有这个字段的旧版 history, 0 会让客户端从头放
	mp.ResumeSeconds = SecondsOrNil(p.ResumeSeconds)
	return mp
}

// SecondsOrNil 下游没设的秒数照样省略, ⛔ 不变成 0。
func SecondsOrNil(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}
