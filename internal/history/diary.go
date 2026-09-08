package history

import (
	"context"
	"errors"
	"sort"
	"time"

	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 日记 —— 观看记录的自动聚合。
//
// ⭐ 用户 2026-09-08 裁定: 日记是【自动聚合】而不是手写条目。
// 热力日历 / 按天分组 / 月度小结全部从 watch_log 算出来, 用户一个字都不用写。
//
// ⚠️ 只从 watch_log 上线那天开始有数据 —— 历史进度点里没有"看了多久"这个信息,
// 回算不出来。⛔ 这是方案的固有代价, 不是缺陷, 要如实告诉用户。

// defaultTZ 用户没给时区时的默认值。
//
// ⚠️ 必须是一个【真实时区】而不是 UTC: 这个站的用户在日本,
// 用 UTC 切日会让上午 9 点之前看的全部落到前一天。
const defaultTZ = "+09:00"

// ErrBadMonth 月份格式非法。
var ErrBadMonth = errors.New("月份格式应为 2006-01")

// DiaryDayView 某一天 (service 层视图)。
type DiaryDayView struct {
	Date     string
	Episodes int
	Seconds  int
	Entries  []DiaryEntryView
}

// DiaryEntryView 某一天里的一部作品。
type DiaryEntryView struct {
	MediaType   string
	MediaID     int64
	EpisodeFrom int32
	EpisodeTo   int32
	Seconds     int
	Info        *client.MediaInfo
}

// DiarySummaryView 月度小结。
type DiarySummaryView struct {
	Month           string
	Titles          int
	Episodes        int
	Seconds         int
	StreakDays      int
	BusiestDate     string
	BusiestEpisodes int
	Days            []DayStat
}

// monthRange 把 "2006-01" 换成 [首日, 末日] 两个日期串。
//
// ⚠️ 末日用"下月首日减一天"算, ⛔ 不要硬编码 28/30/31 或自己判闰年 ——
// 那是一类经典的、只在特定月份才暴露的错。
func monthRange(month string) (string, string, error) {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return "", "", ErrBadMonth
	}
	first := t.Format("2006-01-02")
	last := t.AddDate(0, 1, -1).Format("2006-01-02")
	return first, last, nil
}

// tzOrDefault 归一化时区参数。
//
// ⚠️ 传给 MySQL 的 CONVERT_TZ 需要 '+09:00' 这种偏移量或已加载的时区名。
// ⛔ 直接把 IANA 名 ("Asia/Tokyo") 传进去在没装时区表的实例上会静默返回 NULL,
// 而 NULL 会让那一天的记录整个消失 —— 一个没有报错的数据丢失。
// ⇒ 认识的名字翻成偏移量, 不认识的退回默认值。
func tzOrDefault(tz string) string {
	switch tz {
	case "", "Asia/Tokyo", "JST":
		return defaultTZ
	case "UTC":
		return "+00:00"
	}
	// ⚠️ 已经是偏移量形式就直接用
	if len(tz) == 6 && (tz[0] == '+' || tz[0] == '-') {
		return tz
	}
	return defaultTZ
}

// DiaryByMonth 某月按天 × 作品的观看记录。
func (s *service) DiaryByMonth(ctx context.Context, userID binuuid.ID, month, tz string) ([]DiaryDayView, error) {
	if s.watchLog == nil {
		return nil, nil
	}
	from, to, err := monthRange(month)
	if err != nil {
		return nil, err
	}
	zone := tzOrDefault(tz)

	days, err := s.watchLog.DaysInRange(ctx, userID, from, to, zone)
	if err != nil {
		return nil, err
	}
	entries, err := s.watchLog.EntriesInRange(ctx, userID, from, to, zone)
	if err != nil {
		return nil, err
	}

	byDate := map[string][]DiaryEntryView{}
	byType := map[string][]int64{}
	for _, e := range entries {
		byDate[e.Date] = append(byDate[e.Date], DiaryEntryView{
			MediaType: e.MediaType, MediaID: e.MediaID,
			EpisodeFrom: e.EpisodeFrom, EpisodeTo: e.EpisodeTo, Seconds: e.Seconds,
		})
		byType[e.MediaType] = append(byType[e.MediaType], e.MediaID)
	}

	// ⚠️ enrich 失败【整体降级】为不带 media_info, ⛔ 不让日记读不出来。
	info := s.enrichRefs(ctx, byType)
	out := make([]DiaryDayView, 0, len(days))
	for _, d := range days {
		es := byDate[d.Date]
		for i := range es {
			if m, ok := info[es[i].MediaType]; ok {
				es[i].Info = m[es[i].MediaID]
			}
		}
		out = append(out, DiaryDayView{
			Date: d.Date, Episodes: d.Episodes, Seconds: d.Seconds, Entries: es,
		})
	}
	return out, nil
}

// DiarySummary 某月小结 + 每天集数 (热力图)。
func (s *service) DiarySummary(ctx context.Context, userID binuuid.ID, month, tz string) (*DiarySummaryView, error) {
	if s.watchLog == nil {
		return &DiarySummaryView{Month: month}, nil
	}
	from, to, err := monthRange(month)
	if err != nil {
		return nil, err
	}
	zone := tzOrDefault(tz)

	days, err := s.watchLog.DaysInRange(ctx, userID, from, to, zone)
	if err != nil {
		return nil, err
	}
	entries, err := s.watchLog.EntriesInRange(ctx, userID, from, to, zone)
	if err != nil {
		return nil, err
	}

	titles := map[string]bool{}
	for _, e := range entries {
		titles[e.MediaType+":"+itoa(e.MediaID)] = true
	}
	v := &DiarySummaryView{Month: month, Titles: len(titles), Days: days}
	for _, d := range days {
		v.Episodes += d.Episodes
		v.Seconds += d.Seconds
		if d.Episodes > v.BusiestEpisodes {
			v.BusiestEpisodes, v.BusiestDate = d.Episodes, d.Date
		}
	}
	v.StreakDays = streak(days)
	return v, nil
}

// streak 从最近一个有记录的日子往前数连续天数。
//
// ⚠️ 只在本月范围内数 —— 跨月的连续天数需要再查上个月, 那是一次额外查询,
// 而"连续 8 天"这个数字的用途是给一个人看的成就感, 月初显示得保守一点
// 好过为它多打一次 DB。⛔ 但不要把它说成"总连续天数", 契约里写的是本月。
func streak(days []DayStat) int {
	if len(days) == 0 {
		return 0
	}
	// DaysInRange 返回的是 d DESC, 但排序由 SQL 保证 —— 这里显式再排一次,
	// ⛔ 不依赖调用方的顺序 (一个只在换实现时才暴露的假设)。
	ds := make([]DayStat, len(days))
	copy(ds, days)
	sort.Slice(ds, func(i, j int) bool { return ds[i].Date > ds[j].Date })

	layout := "2006-01-02"
	prev, err := time.Parse(layout, ds[0].Date)
	if err != nil {
		return 0
	}
	n := 1
	for _, d := range ds[1:] {
		cur, err := time.Parse(layout, d.Date)
		if err != nil {
			break
		}
		if prev.AddDate(0, 0, -1).Equal(cur) {
			n++
			prev = cur
			continue
		}
		break
	}
	return n
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

// enrichRefs 按类型批量取标题与封面。
//
// ⚠️ 单类型失败【跳过该类型】而不是整体失败 —— 日记的正文 (你看了什么)
// 来自 watch_log, 它不该因为 media 服务不可用而看不见。
func (s *service) enrichRefs(ctx context.Context, byType map[string][]int64) map[string]map[int64]*client.MediaInfo {
	out := map[string]map[int64]*client.MediaInfo{}
	if s.mediaClient == nil {
		return out
	}
	for mt, ids := range byType {
		infos, err := s.mediaClient.BatchGetByType(ctx, mt, ids)
		if err != nil {
			continue
		}
		out[mt] = infos
	}
	return out
}

var _ = context.Background
