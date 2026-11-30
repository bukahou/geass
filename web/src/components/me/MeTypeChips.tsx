"use client";

/**
 * "我的"各页顶部的类型筛选: [全部] 动漫 剧集 电影 (AV 里番 …)。
 * ⭐ 选中的类型在网址里 (?type=): 可分享、后退回到上一个筛选。
 */
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ContentDomain, MediaType } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, useMediaTypeLabel } from "@/components/desk";
import type { MeTypeSet } from "./meTypes";

/** 本领域的筛选项: 公开 = base; 私密 = adult (私密页挂在 /private 下, 权限已由外层判断) */
export function useMeTypes(set: MeTypeSet, domain: ContentDomain = "public"): MediaType[] {
  return domain === "private" ? set.adult : set.base;
}

export function MeTypeChips({ types, current }: { types: MediaType[]; current: MediaType | null }) {
  const t = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  return (
    <ChipRow label={t("filter")}>
      <ScopeChip selected={current === null} keepScroll href={pathname}>
        {t("filterAll")}
      </ScopeChip>
      {types.map((mt) => (
        <ScopeChip key={mt} selected={current === mt} keepScroll href={`${pathname}?type=${mt}`}>
          {typeLabel(mt)}
        </ScopeChip>
      ))}
    </ChipRow>
  );
}
