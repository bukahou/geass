/**
 * 展示用日期格式化。
 *
 * 后端 DB 里的 release_date 是 DATE (无时区, 语义为 JST 日期), 经 Go 的
 * time.Time (loc=Asia/Tokyo) 序列化后变成 UTC 表示: DB "2026-04-12" → "2026-04-11T15:00:00Z"。
 * 直接 new Date(iso).toLocaleDateString() 会按浏览器时区取日期: JST 浏览器得 04-12 (对),
 * 但 UTC / 美洲浏览器得 04-11 (错一天)。因此显式按 Asia/Tokyo 取日期部分, 任何时区都还原 DB 原值。
 * (实测: DB 2026-04-12 / API 2026-04-11T15:00:00Z / 本函数 → 2026-04-12)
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
