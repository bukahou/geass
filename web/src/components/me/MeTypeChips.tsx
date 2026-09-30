"use client";

/**
 * "我的"各页顶部的类型筛选: [全部] 动漫 剧集 电影 (AV 里番 …)。
 * ⭐ 选中的类型在网址里 (?type=): 可分享、后退回到上一个筛选。
 */
import { useRouter, usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { ScopeChip, useMediaTypeLabel } from "@/components/desk";
import { PERM_ADULT } from "@/components/shell/routes";
import { usePermissions } from "@/components/shell/usePermissions";
import type { MeTypeSet } from "./meTypes";

export function useMeTypes(set: MeTypeSet): MediaType[] {
  const can = usePermissions();
  return can(PERM_ADULT) ? [...set.base, ...set.adult] : set.base;
}

export function MeTypeChips({ types, current }: { types: MediaType[]; current: MediaType | null }) {
  const t = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const router = useRouter();
  const pathname = usePathname();
  const go = (type: MediaType | null) => router.push(type ? `${pathname}?type=${type}` : pathname, { scroll: false });
  return (
    <div className="shelf-scroll flex items-center gap-2 overflow-x-auto">
      <ScopeChip selected={current === null} onClick={() => go(null)}>
        {t("filterAll")}
      </ScopeChip>
      {types.map((mt) => (
        <ScopeChip key={mt} selected={current === mt} onClick={() => go(mt)}>
          {typeLabel(mt)}
        </ScopeChip>
      ))}
    </div>
  );
}
