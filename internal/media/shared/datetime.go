package shared

import "time"

// DatetimeUTC 把从 datetime 列读出的值按【UTC 墙上时间】重新解释成正确的时刻。
//
// datetime 不带时区, 读出来是什么时刻全看读的一方按什么约定解释:
//   - 视频各表的 created_at 是 DEFAULT CURRENT_TIMESTAMP, 由入库脚本的 mysql 会话写入, 会话不设时区,
//     落成的是 TiDB 系统时区 (UTC) 的墙上时间;
//   - DSN 的 loc=Asia/Tokyo 让 driver 把所有 datetime 按东京时间解释 —— 直接转成时刻会早 9 小时。
//
// 这里只取年月日时分秒 (与 driver 用的 loc 无关), 按 UTC 拼回时刻。
// ⛔ timestamp 列 (drama.created_at) 不要用它: 那种列存的是时刻本身, 会话时区换算后已经正确。
// 零值原样返回 (调用方按"没有"处理)。
//
// ⭐ SQL 里要取这类列的日期 / 按日比较时用 CreatedAtSiteDateSQL (同一条约定的 SQL 写法), ⛔ 不写 DATE(created_at)。
func DatetimeUTC(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

// CreatedAtSiteDateSQL SQL 表达式: created_at (存 UTC 墙上时间的 datetime, 约定同 DatetimeUTC) 在站点时区 (JST) 的日期。
//
// ⭐ 与 DatetimeUTC 是同一条约定的两种写法 —— Go 里把读出的值当 UTC 时刻用 DatetimeUTC, SQL 里取日期 / 按日比较用这个;
// 同一行两边给出同一个 JST 日期 (= 客户端按 JST 显示卡片 addedAt 的那一天)。
// ⚠️ 直接 DATE(created_at) 取的是 UTC 日期: JST 0–9 点入库的会早一天。
// ⚠️ CONVERT_TZ 用偏移量而不是 'Asia/Tokyo': 没装时区表的实例上时区名会静默返回 NULL。站点时区没有夏令时, 固定 +09:00。
// ⛔ drama.created_at 是 timestamp (存的是时刻本身), 不适用 —— 与 DatetimeUTC 同一个例外。
const CreatedAtSiteDateSQL = "DATE(CONVERT_TZ(created_at, '+00:00', '+09:00'))"
