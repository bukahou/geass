/**
 * 作品页的展示格式 —— 把已有字段排成人读的样子。
 * ⭐ 只是格式, 不是计算: 进度百分比 / 是否看完 / 资料有哪几行、什么顺序都由后端给, ⛔ 这里不算、不挑、不排。
 */
import { displayName } from "@/components/desk/displayName";
import type { DetailInfoKind } from "@/api/v2/generated/model";

type Translate = (key: string, values?: Record<string, string | number>) => string;

/** 「2 小时 42 分」/「42 分钟」 */
export function formatDuration(seconds: number | undefined, t: Translate): string | null {
  if (!seconds || seconds <= 0) return null;
  // 先四舍五入到分钟再拆小时: 先拆再舍会出现「2 小时 60 分」
  const total = Math.round(seconds / 60);
  const h = Math.floor(total / 60);
  const m = total % 60;
  return h > 0 ? t("duration.hm", { h, m }) : t("duration.m", { m });
}

/**
 * 发售日按【精度】显示: 'YYYY' / 'YYYY-MM' / 'YYYY-MM-DD'。
 *
 * ⚠️ 只拆字符串, ⛔ 不经过 Date —— 'YYYY-MM-DD' 按 JST 解释, 丢进 new Date() 会被当成 UTC 零点,
 *   在 UTC 负时区的浏览器里显示成前一天。
 * ⚠️ 契约: 只知道年 / 月的 (目前只有专辑) 给短串, ⛔ 不要补成 1 月 1 日 —— 那是说了一件假的事。
 */
export function formatReleaseDate(raw: string | undefined, t: Translate): string | null {
  if (!raw) return null;
  const [y, m, d] = raw.split("-").map(Number);
  if (!y) return null;
  if (d) return t("date.ymd", { y, m, d });
  if (m) return t("date.ym", { y, m });
  return t("date.y", { y });
}

/** 选集格子里的集号: 补两位 (3 → "03")。⚠️ 句子里的「第 3 集」直接传数字, 不用它 */
export function episodeLabel(num: number): string {
  return String(num).padStart(2, "0");
}

/** 秒 → "12:40" / "1:02:03" (续播位置) */
export function clockText(sec: number): string {
  const total = Math.max(0, Math.floor(sec));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = String(total % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${s}` : `${m}:${s}`;
}

/** 季度 'YYYY-summer' → 「2023 年夏季」; 认不出的原样 */
export function formatSeason(raw: string, t: Translate): string {
  const m = /^(\d{4})-(winter|spring|summer|autumn)$/.exec(raw);
  return m ? t("season.format", { y: Number(m[1]), s: t(`season.${m[2]}`) }) : raw;
}

/**
 * 「资料」一格的值按 kind 读成人话。count 的单位因行而异 (「28 集」「第 2 季」), 由调用方按 key 给。
 * ⭐ 链接、可点与否不在这里 —— 这里只出文字。
 */
export function formatInfoValue(kind: DetailInfoKind, value: string, o: { t: Translate; locale: string; count?: (n: number) => string }): string {
  switch (kind) {
    case "date":
      return formatReleaseDate(value, o.t) ?? value;
    case "minutes":
      return formatDuration(Number(value) * 60, o.t) ?? value;
    case "count":
      return o.count && Number.isFinite(Number(value)) ? o.count(Number(value)) : value;
    case "season":
      return formatSeason(value, o.t);
    case "region":
      return displayName(value, "region", o.locale);
    case "language":
      return displayName(value, "language", o.locale);
    case "rating":
      return Number.isFinite(Number(value)) ? Number(value).toFixed(1) : value;
    default:
      return value;
  }
}
