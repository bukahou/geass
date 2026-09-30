/**
 * 首页用到的时间文案。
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

/** 页头 eyebrow: 「9 月 30 日 · 周二 · 晚上好」 */
export function greetingLine(now: Date, locale: string, t: Translate): string {
  const hour = Number(new Intl.DateTimeFormat("en-US", { timeZone: TZ, hour: "numeric", hourCycle: "h23" }).format(now));
  const period =
    hour >= 5 && hour < 11 ? "morning"
    : hour >= 11 && hour < 14 ? "noon"
    : hour >= 14 && hour < 18 ? "afternoon"
    : hour >= 18 && hour < 23 ? "evening"
    : "night";
  const date = new Intl.DateTimeFormat(locale === "ja" ? "ja-JP" : "zh-CN", {
    timeZone: TZ,
    month: "long",
    day: "numeric",
    weekday: "short",
  }).format(now);
  return `${date} · ${t(`greeting.${period}`)}`;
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
