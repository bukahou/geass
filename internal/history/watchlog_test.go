package history

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
)

// fakeLog 记下写进来的每一段。
type fakeLog struct {
	rows []*WatchLog
	days []string
}

func (f *fakeLog) AppendOrMerge(_ context.Context, w *WatchLog, _ time.Duration) error {
	f.rows = append(f.rows, w)
	return nil
}
func (f *fakeLog) DaysInRange(context.Context, binuuid.ID, string, string, string, []string) ([]DayStat, error) {
	return nil, nil
}
func (f *fakeLog) EntriesInRange(context.Context, binuuid.ID, string, string, string, []string) ([]DayEntry, error) {
	return nil, nil
}
func (f *fakeLog) DistinctDaysUpTo(_ context.Context, _ binuuid.ID, _ string, _ string, _ int, _ []string) ([]string, error) {
	return f.days, nil
}

func svcWithLog() (*service, *fakeLog) {
	l := &fakeLog{}
	return &service{watchLog: l}, l
}

func uid(t *testing.T) binuuid.ID {
	t.Helper()
	id, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// ⭐⭐ 这一组守的是整个日记数据的可信度。
// 时长是从"两次上报的位置差"推出来的, 而位置差【不等于】看了多久 ——
// 用户拖一下进度条就能造出几小时。

func Test观看日志_拖动进度条被压回真实经过时间(t *testing.T) {
	s, log := svcWithLog()
	now := time.Now()
	// 上次在第 10 秒, 30 秒前上报过; 这次直接跳到第 3600 秒 (拖了进度条)
	prev := &History{WatchDuration: 10, PlayedAt: now.Add(-30 * time.Second)}
	s.recordWatchDelta(context.Background(), uid(t), "anime", 1, 1, prev, 3600, now)

	if len(log.rows) != 1 {
		t.Fatalf("应记一段, 实际 %d", len(log.rows))
	}
	if got := log.rows[0].Seconds; got != 30 {
		t.Fatalf("拖动应被压回 30 秒 (真实经过时间), 实际 %d —— 不压的话拖一下就刷出一小时", got)
	}
}

// 对照: 正常观看时【不】被压 —— 否则上面那个 30 可能只是"永远等于经过时间"。
func Test观看日志_正常观看按位置差记(t *testing.T) {
	s, log := svcWithLog()
	now := time.Now()
	// 30 秒前在第 10 秒, 现在第 25 秒 —— 位置差 15 < 经过 30
	prev := &History{WatchDuration: 10, PlayedAt: now.Add(-30 * time.Second)}
	s.recordWatchDelta(context.Background(), uid(t), "anime", 1, 1, prev, 25, now)

	if len(log.rows) != 1 || log.rows[0].Seconds != 15 {
		t.Fatalf("正常观看应记位置差 15, 实际 %+v", log.rows)
	}
}

func Test观看日志_往回拖不记(t *testing.T) {
	s, log := svcWithLog()
	now := time.Now()
	prev := &History{WatchDuration: 100, PlayedAt: now.Add(-10 * time.Second)}
	s.recordWatchDelta(context.Background(), uid(t), "anime", 1, 1, prev, 40, now)
	if len(log.rows) != 0 {
		t.Fatalf("往回拖不该记 (更不该记负数), 实际 %+v", log.rows)
	}
}

// ⚠️ 兜底: 经过时间本身异常时 (客户端时钟跳变 / 进程挂起恢复) 也不该记进几小时。
func Test观看日志_经过时间异常时封顶(t *testing.T) {
	s, log := svcWithLog()
	now := time.Now()
	// "上次上报"在 10 小时前, 位置差也很大
	prev := &History{WatchDuration: 0, PlayedAt: now.Add(-10 * time.Hour)}
	s.recordWatchDelta(context.Background(), uid(t), "anime", 1, 1, prev, 36000, now)
	if len(log.rows) != 1 {
		t.Fatalf("应记一段, 实际 %d", len(log.rows))
	}
	if got := log.rows[0].Seconds; got != maxSaneDelta {
		t.Fatalf("应封顶到 %d 秒, 实际 %d", maxSaneDelta, got)
	}
}

// 第一次看 (没有 prev) 按新位置记, 但同样受兜底上限约束。
func Test观看日志_首次上报(t *testing.T) {
	s, log := svcWithLog()
	s.recordWatchDelta(context.Background(), uid(t), "anime", 1, 1, nil, 42, time.Now())
	if len(log.rows) != 1 || log.rows[0].Seconds != 42 {
		t.Fatalf("首次应记 42 秒, 实际 %+v", log.rows)
	}
}

// startedAt 是【这一段的开始】, 不是上报时刻 —— 否则热力日历会把
// 跨零点的那一段整段算到第二天。
func Test观看日志_起点是本段开始而非上报时刻(t *testing.T) {
	s, log := svcWithLog()
	now := time.Date(2026, 9, 8, 0, 0, 20, 0, time.UTC) // 零点过 20 秒上报
	prev := &History{WatchDuration: 0, PlayedAt: now.Add(-40 * time.Second)}
	s.recordWatchDelta(context.Background(), uid(t), "anime", 1, 1, prev, 40, now)

	want := now.Add(-40 * time.Second) // 应落在前一天 23:59:40
	if !log.rows[0].StartedAt.Equal(want) {
		t.Fatalf("起点应是 %v (本段开始), 实际 %v", want, log.rows[0].StartedAt)
	}
	if log.rows[0].StartedAt.Day() == now.Day() {
		t.Fatal("对照失败: 用例没有跨零点, 测不出这件事")
	}
}

// ===== 月份与连续天数 =====

// ⚠️ 月末用"下月首日减一天"算 —— ⛔ 硬编码 28/30/31 是一类只在特定月份
// 才暴露的错。这里把二月与闰年都测到。
func Test月份范围_含闰年(t *testing.T) {
	cases := map[string][2]string{
		"2026-09": {"2026-09-01", "2026-09-30"},
		"2026-02": {"2026-02-01", "2026-02-28"},
		"2024-02": {"2024-02-01", "2024-02-29"}, // 闰年
		"2026-12": {"2026-12-01", "2026-12-31"},
	}
	for m, want := range cases {
		from, to, err := monthRange(m)
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		if from != want[0] || to != want[1] {
			t.Fatalf("%s: 期望 %v, 实际 %s..%s", m, want, from, to)
		}
	}
	if _, _, err := monthRange("2026/09"); err == nil {
		t.Fatal("非法月份应报错")
	}
}

func Test连续天数(t *testing.T) {
	mk := func(ds ...string) []DayStat {
		out := make([]DayStat, 0, len(ds))
		for _, d := range ds {
			out = append(out, DayStat{Date: d, Episodes: 1})
		}
		return out
	}
	// 连续三天
	if n := streak(mk("2026-09-08", "2026-09-07", "2026-09-06")); n != 3 {
		t.Fatalf("应为 3, 实际 %d", n)
	}
	// 中间断了 → 只数到断点
	if n := streak(mk("2026-09-08", "2026-09-07", "2026-09-05")); n != 2 {
		t.Fatalf("断点后应停, 期望 2, 实际 %d", n)
	}
	// ⭐ 顺序无关: 传进来是乱序也要对 —— ⛔ 不依赖调用方的排序
	if n := streak(mk("2026-09-06", "2026-09-08", "2026-09-07")); n != 3 {
		t.Fatalf("乱序输入也应为 3, 实际 %d", n)
	}
	if n := streak(nil); n != 0 {
		t.Fatalf("空应为 0, 实际 %d", n)
	}
}

// ⚠️ IANA 名直接塞进 MySQL 的 CONVERT_TZ, 在没装时区表的实例上会静默返回 NULL,
// 而 NULL 会让那一天的记录整个消失 —— 一个没有报错的数据丢失。
func Test时区_翻成偏移量(t *testing.T) {
	for in, want := range map[string]string{
		"":           "+09:00",
		"Asia/Tokyo": "+09:00",
		"JST":        "+09:00",
		"UTC":        "+00:00",
		"+08:00":     "+08:00",
		"胡说八道":       "+09:00", // 不认识的退回默认, ⛔ 不透传
	} {
		if got := tzOrDefault(in); got != want {
			t.Fatalf("%q 应翻成 %q, 实际 %q", in, want, got)
		}
	}
}

// ⭐ 2026-09-08 iOS 评审指出的缺陷: 连续天数只在本月内数的话,
// 9 月 1 日会显示"连续 1 天", 哪怕 8 月底连着看了一周 ——
// 那不是精度问题, 是【显示了一个错误的数字】, 而设计稿把它当头条。
func Test连续天数_跨月(t *testing.T) {
	l := &fakeLog{days: []string{
		"2026-09-01", "2026-08-31", "2026-08-30", "2026-08-29",
		"2026-08-28", "2026-08-27", "2026-08-26", "2026-08-25",
	}}
	s := &service{watchLog: l}
	// 本月只有 1 天有记录
	thisMonth := []DayStat{{Date: "2026-09-01", Episodes: 1}}

	got := s.realStreak(context.Background(), uid(t), thisMonth, "+09:00", nil)
	if got != 8 {
		t.Fatalf("跨月应数出 8 天, 实际 %d", got)
	}
	// 对照: 只按本月数的话是 1 —— 证明上面那个 8 确实来自跨月查询。
	if only := streak(thisMonth); only != 1 {
		t.Fatalf("对照失败: 只按本月应是 1, 实际 %d", only)
	}
}

// 查不到时退回"只按本月数" —— 少算好过不显示。
func Test连续天数_查询失败时降级(t *testing.T) {
	s := &service{watchLog: &fakeLog{days: nil}}
	got := s.realStreak(context.Background(), uid(t),
		[]DayStat{{Date: "2026-09-02"}, {Date: "2026-09-01"}}, "+09:00", nil)
	if got != 2 {
		t.Fatalf("降级后应按本月数出 2, 实际 %d", got)
	}
}
