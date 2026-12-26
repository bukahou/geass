/**
 * 「我的」各页的展示格式 —— 只把已有字段排成人读的样子, ⛔ 不做判断 (看没看完、进度由后端给)。
 *
 * ⚠️ 日期与时刻钉在 JST: 全站时间语义都是东京时间 (后端日记、历史按 JST 切日)。
 */
import { SITE_TIME_ZONE as TZ } from "@/i18n/siteTimeZone";

type Translate = (key: string, values?: Record<string, string | number>) => string;

/** JST 下的 "YYYY-MM-DD" —— 按天分组、比较「是不是同一天」用 */
export function jstDay(iso: string | Date): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: TZ, year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date(iso));
}

/** JST 下的「21:14」 */
export function jstTime(iso: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, { timeZone: TZ, hour: "2-digit", minute: "2-digit", hour12: false }).format(new Date(iso));
}

/** 「今天 21:14」/「昨天 21:14」/「11月29日 21:14」 */
export function whenLabel(iso: string, locale: string, t: Translate): string {
  const days = Math.round((Date.parse(jstDay(new Date())) - Date.parse(jstDay(iso))) / 86_400_000);
  const day =
    days <= 0 ? t("today") : days === 1 ? t("yesterday") : new Intl.DateTimeFormat(locale, { timeZone: TZ, month: "short", day: "numeric" }).format(new Date(iso));
  return `${day} ${jstTime(iso, locale)}`;
}

/** 「11 分钟」/「1 小时 5 分钟」(按分钟向上取: 还剩 20 秒也说「1 分钟」, ⛔ 不说「0 分钟」) */
export function minutesLabel(seconds: number, t: Translate): string {
  const total = Math.max(1, Math.ceil(seconds / 60));
  const h = Math.floor(total / 60);
  const m = total % 60;
  return h > 0 ? (m > 0 ? t("dur.hm", { h, m }) : t("dur.h", { h })) : t("dur.m", { m });
}

/** 播放位置「12:40」/「1:05:10」 */
export function clockLabel(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${ss}` : `${m}:${ss}`;
}

/** 还剩多久: 两个字段都有、且还没放完时才有; 否则 null (不显示, ⛔ 不编) */
export function remainingSeconds(watched?: number, total?: number): number | null {
  if (watched === undefined || !total || total <= watched) return null;
  return total - watched;
}
