"use client";

/**
 * "我的"各页的类型筛选: 只看 [全部] 动画 电影 剧集 (AV 里番 …)。
 * ⭐ 选中的类型在网址里 (?type=): 可分享、后退回到上一个筛选。
 */
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, useMediaTypeLabel } from "@/components/desk";
import s from "./Me.module.css";

/** @param types 能筛的类型 (见 useTypeFilter): 还没取回来时先占住这一排, 没取到时整排不出现 */
export function MeTypeChips({ types, current }: { types?: MediaType[] | null; current?: MediaType | null }) {
  const t = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  if (types === null) return null;
  return (
    <div className={s.filters}>
      <b>{t("only")}</b>
      <ChipRow label={t("filter")}>
        <ScopeChip selected={current === null} keepScroll href={pathname}>
          {t("filterAll")}
        </ScopeChip>
        {types?.map((mt) => (
          <ScopeChip key={mt} selected={current === mt} keepScroll href={`${pathname}?type=${mt}`}>
            {typeLabel(mt)}
          </ScopeChip>
        ))}
      </ChipRow>
    </div>
  );
}
