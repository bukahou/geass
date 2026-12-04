/**
 * 私密卡片上的字 —— 把卡片上已有的字段排成行 (展示格式, 不是业务判断, 所以在前端)。
 *
 *   竖版海报卡   主演名 (AV) / 片名            番号 · 年份 (AV) / 制作 · 年份
 *   横版卡       片名                          工作室 / 出演 · N 集 · 年份
 *
 * ⭐ 哪一类的大字写主演名、哪一类写年份, 全看领域配置 (castHeadline / released), ⛔ 这里不写 if (type === …)。
 * ⛔ 番号用后端给的 code, 不从 title 里拆 (title 仍是「番号 片名」)。
 */
import type { MediaCard } from "@/api/v2/generated/model";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";

type Translate = (key: string, values?: Record<string, string | number>) => string;

const srcOf = (card: MediaCard) => sourceOf(privateDomain, card.mediaType);

/** 主演 / 出演一行: 两位以内「A · B」, 更多「A · B 等 N 人」(N 是后端给的 castCount) */
export function castText(card: MediaCard, t: Translate): string | undefined {
  const cast = card.cast ?? [];
  if (!cast.length) return undefined;
  const total = Math.max(card.castCount ?? cast.length, cast.length);
  return total > 2 ? t("castMore", { names: cast.slice(0, 2).join(" · "), n: total }) : cast.join(" · ");
}

/** 这一类的大字写主演名 (且这部有主演资料) */
export function castHeadline(card: MediaCard): boolean {
  return !!srcOf(card)?.castHeadline && !!card.cast?.length;
}

/** 片名 (AV 不带番号的 workTitle; 其余就是 title) */
export const workTitleOf = (card: MediaCard): string => card.workTitle ?? card.title;

/** 大字: 主演名或片名 */
export function headlineOf(card: MediaCard, t: Translate): string {
  return (castHeadline(card) && castText(card, t)) || workTitleOf(card);
}

/** 这一类的发布日靠得住 (配了「最新发布」的类型) —— 靠不住的不写年份 */
const dated = (card: MediaCard) => !!srcOf(card)?.released;

/** 竖版海报卡的第二行: 有番号 → 番号 · 年份; 没有 → 制作 · 年份 */
export function jacketMeta(card: MediaCard): { code?: string; rest: string } {
  const year = dated(card) && card.year ? String(card.year) : "";
  return card.code ? { code: card.code, rest: year } : { rest: [card.maker, year].filter(Boolean).join(" · ") };
}

/** 横版卡的副文案: 工作室 / 出演 · N 集 · 年份 */
export function wideMeta(card: MediaCard, t: Translate): string {
  return [
    card.maker ?? card.cast?.join(" · "),
    card.totalEpisodes && card.totalEpisodes > 1 ? t("epsN", { n: card.totalEpisodes }) : null,
    dated(card) && card.year ? String(card.year) : null,
  ]
    .filter(Boolean)
    .join(" · ");
}
