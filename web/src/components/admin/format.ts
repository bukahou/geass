/**
 * 后台的展示格式 —— 只把已有字段排成人读的样子。
 * ⭐ 「现在」由调用方给 (响应里的 generatedAt), 不读本机时钟: 本机时钟不准时, 相对时间会与统计的「今天」对不上。
 */
import type { MediaType } from "@/api/v2/generated/model";
import { jstDay, jstTime } from "@/components/me/format";

export interface DurationPart {
  value: number;
  unit: string;
}

/** 时长拆成「数 + 单位」: 不到一分钟说秒, 否则四舍五入到分钟; 整点不带「0 分」 */
export function durationParts(seconds: number): DurationPart[] {
  if (seconds < 60) return [{ value: seconds, unit: "秒" }];
  const total = Math.round(seconds / 60);
  if (total < 60) return [{ value: total, unit: "分钟" }];
  const h = Math.floor(total / 60);
  const m = total % 60;
  return m ? [{ value: h, unit: "小时" }, { value: m, unit: "分" }] : [{ value: h, unit: "小时" }];
}

/** 「45 秒」「12 分钟」「2 小时 5 分」 */
export const durationText = (seconds: number) =>
  durationParts(seconds)
    .map((p) => `${formatCount(p.value)} ${p.unit}`)
    .join(" ");

export const formatCount = (n: number) => n.toLocaleString("zh-CN");

/** 比例: 不到一成时带一位小数, 否则看不出差别 */
export function percentText(ratio: number): string {
  const pc = ratio * 100;
  return `${pc > 0 && pc < 10 ? pc.toFixed(1) : Math.round(pc)}%`;
}

/** 「刚刚 / 8 分钟前 / 今天 14:20 / 昨天 09:05 / 6 天前 / 2026-10-02」 */
export function whenText(iso: string, now: string): string {
  const minutes = Math.round((Date.parse(now) - Date.parse(iso)) / 60_000);
  if (minutes < 1) return "刚刚";
  if (minutes < 60) return `${minutes} 分钟前`;
  const days = Math.round((Date.parse(jstDay(now)) - Date.parse(jstDay(iso))) / 86_400_000);
  if (days <= 0) return `今天 ${jstTime(iso, "zh-CN")}`;
  if (days === 1) return `昨天 ${jstTime(iso, "zh-CN")}`;
  return days < 30 ? `${days} 天前` : jstDay(iso);
}

/** 完整时刻 (鼠标停在相对时间上看): 「2026-12-05 14:20」 */
export const momentText = (iso: string) => `${jstDay(iso)} ${jstTime(iso, "zh-CN")}`;

/** 「12/05」—— 接受日期串或时刻 (时刻按东京时间取日) */
export function monthDayText(value: string): string {
  const day = value.length === 10 ? value : jstDay(value);
  return day.slice(5).replace("-", "/");
}

/** 类型名: 后台的片库表按主站导航的叫法, 专辑那一类叫「音乐」 */
export function adminTypeName(mediaType: MediaType, label: (t: MediaType) => string): string {
  return mediaType === "album" ? "音乐" : label(mediaType);
}

