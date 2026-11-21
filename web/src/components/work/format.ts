/**
 * 作品页的展示格式 —— 把已有字段排成人读的样子。
 * ⭐ 只是格式, 不是计算: 进度百分比 / 是否看完这类判断由下游给, ⛔ 这里不算。
 */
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

/** 集号补两位: 3 → "03" */
export function episodeLabel(num: number): string {
  return String(num).padStart(2, "0");
}
