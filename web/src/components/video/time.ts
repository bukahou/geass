/**
 * 「继续看」那一行的相对日期。
 *
 * ⚠️ 全部钉在 JST —— 全站时间语义都是东京时间 (后端日记按 JST 切日)。
 *   用浏览器本地时区的话, 人在国外时"晚上好"和日记的日期会对不上。
 */
const TZ = "Asia/Tokyo";

type Translate = (key: string, values?: Record<string, string | number>) => string;

/** JST 下的年月日, 用来比较"是不是同一天" */
function jstDay(date: Date): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: TZ, year: "numeric", month: "2-digit", day: "2-digit" }).format(date);
}

/**
 * 「今天 / 昨天 / 3 天前 / 9月12日」—— 正在看那一行的第二段。
 * ⛔ 不写"还剩 N 分钟": 那只在"正看到一半"时算得出, 几张并列时格式不统一就没法比 (iOS 同理)。
 */
export function relativeDay(iso: string | undefined, now: Date, locale: string, t: Translate): string | null {
  if (!iso) return null;
  const then = new Date(iso);
  if (Number.isNaN(then.getTime())) return null;
  const days = Math.round((Date.parse(jstDay(now)) - Date.parse(jstDay(then))) / 86_400_000);
  if (days <= 0) return t("relative.today");
  if (days === 1) return t("relative.yesterday");
  if (days < 7) return t("relative.daysAgo", { n: days });
  return new Intl.DateTimeFormat(locale === "ja" ? "ja-JP" : "zh-CN", { timeZone: TZ, month: "numeric", day: "numeric" }).format(then);
}
