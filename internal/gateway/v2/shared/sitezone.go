package shared

import "time"

// 站点时区 —— 网关里所有「按日期理解时间」的地方共用这一处:
// 发行日的年份与日期 (DateOf / yearOf)、案头的「今天」、日记按哪个时区切日。
//
// ⚠️ 它与存储一侧是同一个事实: DB 存的是 JST 墙上时间 (release_date 是 JST 当天 00:00),
// history 切日的默认值也是它。要换时区, 存储与下游要一起换, ⛔ 不能只改这里。
const SiteZoneName = "Asia/Tokyo"

// SiteZone 是 SiteZoneName 的固定偏移形式 (日本没有夏令时), 不依赖镜像里有没有 tzdata。
// ⚠️ 必须显式用它: 容器里 TZ 是 UTC, 用本地时间会让日本时间早上 9 点前的「今天」还是昨天。
var SiteZone = time.FixedZone("JST", 9*60*60)
