package history

import (
	"context"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 观看时长日志 —— 日记的原料。
//
// # ⭐ 为什么需要它
//
// history 只存【位置】(看到第几秒), 算不出【看了多久】。而日记要画的是
// 热力日历与月度小结, 那需要时长。
//
// # ⚠️ 时长是【差分推导】出来的, 不是客户端报的
//
// 客户端每 ~10 秒上报一次位置。两次上报之间的位置差就是这一段看了多久 ——
// 前提是它没被拖动过。⇒ delta = clamp(位置差, 0, 距上次上报的真实经过时间)。
//
// ⛔ 不 clamp 上界的话, 用户拖一下进度条就能刷出几小时观看量 ——
// 而热力日历与"本月看了 9 小时"全都会跟着错。
// ⛔ 不 clamp 下界的话, 往回拖会写出负数。
//
// ⚠️ 上线后日记【只从上线那天开始有数据】: 历史进度点里没有时长这个信息,
// 回算不出来。这不是缺陷, 是这个方案的固有代价 —— 要如实告诉用户。
//
// # ⭐ 为什么不改 UpdateProgress 的请求形状
//
// 那是 v1 契约, web 与旧 iOS 都在用, 而 v1 冻结。⇒ 只在服务内部多写一张表,
// 客户端零改动 (iOS 评审确认过: 现在就是每 10 秒上报一次 + 退出时补报)。

// mergeWindow 同一集在这个时间内的连续上报并入上一行。
//
// ⚠️ 5 分钟对 10 秒上报是合适的: 它把一次连续观看合成一行, 而中间隔了
// 5 分钟以上就确实该算两段 (去倒了杯水回来接着看, 仍算同一段;
// 关掉过一小时再看, 算两段)。
const mergeWindow = 5 * time.Minute

// maxSaneDelta 单次上报能记的最大秒数。
//
// ⚠️ 兜底: 万一"距上次上报的经过时间"也异常 (客户端时钟跳变、进程挂起后恢复),
// 也不该一次记进几个小时。取 30 分钟 —— 比任何正常的上报间隔都大得多。
const maxSaneDelta = int32(30 * 60)

// recordWatchDelta 把一次进度上报转换成"这一段看了多久"并落库。
//
// ⚠️ 它【永不返回错误给调用方】: 观看日志是【附带产物】, 写失败不该让
// "保存播放进度"这个主操作失败 —— 用户会以为进度没存上而重看一遍。
// ⇒ 失败只记日志。
func (s *service) recordWatchDelta(ctx context.Context, userID binuuid.ID,
	mediaType string, mediaID int64, episode int32, prev *History, newPos int32, now time.Time) {

	if s.watchLog == nil {
		return
	}
	delta := newPos
	elapsed := maxSaneDelta

	if prev != nil {
		delta = newPos - prev.WatchDuration
		// ⚠️ 上界取"距上次上报的真实经过时间"—— 位置差再大也不可能超过它。
		if !prev.PlayedAt.IsZero() {
			if e := int32(now.Sub(prev.PlayedAt).Seconds()); e >= 0 && e < elapsed {
				elapsed = e
			}
		}
	}
	if delta <= 0 {
		return // 往回拖 / 没动 → 不记
	}
	if delta > elapsed {
		delta = elapsed // ⭐ 拖动进度条被压回真实经过时间
	}
	if delta <= 0 {
		return
	}
	if episode < 1 {
		episode = 1
	}

	if err := s.watchLog.AppendOrMerge(ctx, &WatchLog{
		UserID: userID, MediaType: mediaType, MediaID: mediaID,
		Episode: episode, StartedAt: now.Add(-time.Duration(delta) * time.Second), Seconds: delta,
	}, mergeWindow); err != nil {
		s.logWatchLogFailure(ctx, err)
	}
}
