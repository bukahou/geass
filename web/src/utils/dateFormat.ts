/**
 * 展示用日期格式化。
 *
 * 后端 DB 里的 release_date 是 DATE (无时区, 语义为 JST 日期), 经 Go 的
 * time.Time (loc=Asia/Tokyo) 序列化后变成 "2026-04-11T15:00:00Z" —— 即 JST 4/11 00:00。
 * 若直接 new Date(iso).toLocaleDateString() 在非 JST 浏览器会漂移一天 (UTC 下显示 4/11 15:00 没问题,
 * 但 JST 浏览器会显示 4/12)。因此必须显式按 Asia/Tokyo 取日期部分, 还原 DB 原值。
 */
const JST_DATE = new Intl.DateTimeFormat("sv-SE", {
  timeZone: "Asia/Tokyo",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
});

/** ISO 时间串 → "YYYY-MM-DD" (JST)。已是纯日期的原样返回; 解析失败原样返回, 不抛。 */
export function formatReleaseDate(iso: string | undefined | null): string {
  if (!iso) return "";
  if (/^\d{4}-\d{2}-\d{2}$/.test(iso)) return iso;
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : JST_DATE.format(d); // sv-SE locale 天然输出 YYYY-MM-DD
}
