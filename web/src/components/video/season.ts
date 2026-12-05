"use client";

/**
 * 番剧季度的显示: 名称 (冬季 / 1 – 3 月) 与颜色 —— ⭐ 四季色只用在季度上, ⛔ 不拿来装饰。
 */
import { useTranslations } from "next-intl";
import type { Season } from "@/api/v2/generated/model";

export const SEASONS: Season[] = ["winter", "spring", "summer", "autumn"];

export const SEASON_COLOR: Record<Season, string> = {
  winter: "var(--winter)",
  spring: "var(--spring)",
  summer: "var(--summer)",
  autumn: "var(--autumn)",
};

/** seasonName("summer") → 夏季; seasonName("summer", "months") → 7 – 9 月; "short" → 夏 */
export function useSeasonName(): (season: Season, form?: "name" | "months" | "short") => string {
  const t = useTranslations("season");
  return (season, form = "name") => t(`${form}.${season}`);
}
