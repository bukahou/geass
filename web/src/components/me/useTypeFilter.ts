"use client";

/**
 * "我的"各页的类型筛选: 能筛哪几类 (后端说的, 见 shell/typeRules) 与现在选中的那一类 (网址里的 ?type=)。
 *
 * ⭐ 后端没答上来: 那一排筛选不出现, 列表照常 (不筛)。
 * ⚠️ 用到的组件要包在 Suspense 里 (useSearchParams)。
 */
import { useSearchParams } from "next/navigation";
import type { ContentDomain, MediaType } from "@/api/v2/generated/model";
import { useTypesWith } from "@/components/shell/useLibraryCounts";
import type { TypeRule } from "@/components/shell/typeRules";

export interface TypeFilter {
  /** undefined = 还没取回来, null = 没取到 */
  types?: MediaType[] | null;
  /** 选中的类型; null = 不筛; undefined = 网址里点了一类、还不知道能不能筛 —— 先别取列表, 免得取两遍 */
  type?: MediaType | null;
}

export function useTypeFilter(rule: TypeRule, domain: ContentDomain = "public"): TypeFilter {
  const types = useTypesWith(rule, domain);
  const picked = useSearchParams().get("type");
  if (!picked) return { types, type: null };
  return { types, type: types === undefined ? undefined : (types?.find((mt) => mt === picked) ?? null) };
}
