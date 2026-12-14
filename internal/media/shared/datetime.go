package shared

// CreatedAtSiteDateSQL SQL 表达式: created_at (存 UTC 墙上时间的 datetime, 约定同 gormdb.DatetimeUTC) 在站点时区 (JST) 的日期。
//
// ⭐ 与 gormdb.DatetimeUTC 是同一条约定的两种写法 —— Go 里把读出的值当 UTC 时刻用 gormdb.DatetimeUTC, SQL 里取日期 / 按日比较用这个;
// 同一行两边给出同一个 JST 日期 (= 客户端按 JST 显示卡片 addedAt 的那一天)。
// ⚠️ 直接 DATE(created_at) 取的是 UTC 日期: JST 0–9 点入库的会早一天。
// ⚠️ CONVERT_TZ 用偏移量而不是 'Asia/Tokyo': 没装时区表的实例上时区名会静默返回 NULL。站点时区没有夏令时, 固定 +09:00。
// ⛔ drama.created_at 是 timestamp (存的是时刻本身), 不适用 —— 与 gormdb.DatetimeUTC 同一个例外。
const CreatedAtSiteDateSQL = "DATE(CONVERT_TZ(created_at, '+00:00', '+09:00'))"
