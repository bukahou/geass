package detail

import (
	"slices"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// setResume 点「播放」时从哪开始 → myState 的 resumeEpisode / resumeSeconds (同时给、同时不给)。
//
// ⭐ 能不能续、从第几秒续都是 history 判的 (ResumePoint); 这里只把它对到选集上 —— 选集只有详情这一侧知道:
//   - 「从头」(episode = 0) 换成实际的第一集
//   - 只有一集可放: 就是那一集 (不看记录里的集号)
//   - 那一集已经不在选集里: 从头 (⛔ 不把它的秒数套到别的集上)
//
// ⛔ at 为 nil (访客 / 取不到 / 旧版 history) 或没有可播放的集时什么都不设 —— 不给一个「从头」,
// 否则客户端从头放、再把从头的位置报上去, 库里的真实进度就没了。
func setResume(s *api.MyMediaState, at *historyv1.ResumePoint, eps []api.Episode) {
	if s == nil || at == nil || len(eps) == 0 {
		return
	}
	episode, seconds := int(at.GetEpisode()), int(at.GetSeconds())
	inList := slices.ContainsFunc(eps, func(e api.Episode) bool { return e.Num == episode })
	if episode != 0 && !inList && len(eps) > 1 {
		seconds = 0
	}
	if !inList {
		episode = eps[0].Num
	}
	s.ResumeEpisode, s.ResumeSeconds = &episode, &seconds
}
