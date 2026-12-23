package admin

import (
	"fmt"
	"time"
)

// siteZone 站点时区: 「今天」「每天」「几点」「本月」都按它切。
//
// 它也是 watch_log.started_at / history.played_at / user_logins.login_time 三列墙上时间所属的时区
// (都是 datetime, 由各服务写入, 连接串 loc=Asia/Tokyo 让 driver 按东京时间落库) ——
// 所以对这三列切天只要取日期部分, ⛔ 不要再换算一次时区。
// ⚠️ 媒体表的 created_at 不是这个约定, 见 mediaTable.CreatedAtIsTimestamp。
var siteZone = time.FixedZone("Asia/Tokyo", siteOffsetHours*60*60)

const (
	siteOffsetHours = 9

	dateLayout     = "2006-01-02"
	wallTimeLayout = "2006-01-02 15:04:05"
	minuteLayout   = "2006-01-02 15:04"
)

// dayWindow 连续若干天, 半开区间 [From, To), 两端都是站点时区的零点。
type dayWindow struct{ From, To time.Time }

// startOfDay now 所在那天 (站点时区) 的零点。
func startOfDay(now time.Time) time.Time {
	n := now.In(siteZone)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, siteZone)
}

// startOfMonth now 所在那个月 (站点时区) 1 日的零点。
func startOfMonth(now time.Time) time.Time {
	n := now.In(siteZone)
	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, siteZone)
}

// lastDays 最近 n 天 (含今天)。
func lastDays(now time.Time, n int) dayWindow {
	tomorrow := startOfDay(now).AddDate(0, 0, 1)
	return dayWindow{From: tomorrow.AddDate(0, 0, -n), To: tomorrow}
}

// dates 窗口里的每一天, 从旧到新。
func (w dayWindow) dates() []string {
	var out []string
	for d := w.From; d.Before(w.To); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(dateLayout))
	}
	return out
}

// siteWallTime 把时刻写成站点时区的墙上时间, 用来与上面三列比较。
func siteWallTime(t time.Time) string { return t.In(siteZone).Format(wallTimeLayout) }

// createdAtWallTime 把时刻写成能与 t 的 created_at 比较的墙上时间:
// timestamp 列按会话时区 (连接串 time_zone=+09:00) 比较, datetime 列存的是 UTC 墙上时间。
func (t mediaTable) createdAtWallTime(at time.Time) string {
	if t.CreatedAtIsTimestamp {
		return siteWallTime(at)
	}
	return at.UTC().Format(wallTimeLayout)
}

// createdAtSiteExpr created_at 换成站点时区墙上时间的 SQL 表达式 (媒体表别名 m)。跨类型排序前必须先换算:
// 各表列类型不同 (见 mediaTable.CreatedAtIsTimestamp), 直接比会差 9 小时。读出来经连接串的 loc 解析就是真实时刻。
func (t mediaTable) createdAtSiteExpr() string {
	if t.CreatedAtIsTimestamp {
		return "CAST(m.created_at AS DATETIME)"
	}
	return fmt.Sprintf("DATE_ADD(m.created_at, INTERVAL %d HOUR)", siteOffsetHours)
}
