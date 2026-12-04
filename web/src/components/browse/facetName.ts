"use client";

/**
 * 维度的叫法 —— 同一个 field 在不同类型下叫法不同 (maker: AV「厂牌」/ 里番「制作」; actor: 电影「主演」/ 短剧「出演」)。
 * ⭐ 通用的叫法在 work.facet.*, 只有不一样的那几处在 work.facetOf.<类型>.*; 筛选行、维度页、作品页都从这里取, ⛔ 不各写一份。
 */
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";

export function useFacetName(): (mediaType: MediaType, field: string) => string {
  const t = useTranslations("work");
  return (mediaType, field) => {
    if (t.has(`facetOf.${mediaType}.${field}`)) return t(`facetOf.${mediaType}.${field}`);
    return t.has(`facet.${field}`) ? t(`facet.${field}`) : field;
  };
}
