package gormdb

import "time"

// DatetimeUTC 把从 datetime 列读出的值按【UTC 墙上时间】重新解释成正确的时刻。
//
// datetime 不带时区, 读出来是什么时刻全看读的一方按什么约定解释:
//   - 媒体各表的 created_at 是 DEFAULT CURRENT_TIMESTAMP, 由入库脚本的 mysql 会话写入, 会话不设时区,
//     落成的是 TiDB 系统时区 (UTC) 的墙上时间;
//   - DSN 的 loc=Asia/Tokyo 让 driver 把所有 datetime 按东京时间解释 —— 直接转成时刻会早 9 小时。
//
// 这里只取年月日时分秒 (与 driver 用的 loc 无关), 按 UTC 拼回时刻。
// 读这类列的服务 (media 各资源、admin 的最近入库) 都经这一个函数, 约定只在这里写一次。
// ⛔ timestamp 列 (drama.created_at) 不要用它: 那种列存的是时刻本身, 会话时区换算后已经正确。
// 零值原样返回 (调用方按"没有"处理)。
func DatetimeUTC(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}
