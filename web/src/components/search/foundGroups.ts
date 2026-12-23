/** 搜索结果与「补上没搜成的那几类」—— 搜索页与搜索面板共用 */
import type { ActressCount, MissingPart, SearchGroup, SearchResult } from "@/api/v2/generated/model";

export interface Found {
  q: string;
  groups: SearchGroup[];
  actresses?: ActressCount[];
  missing?: MissingPart[];
}

export const foundOf = (q: string, r: SearchResult | null | undefined): Found => ({
  q,
  groups: (r?.groups ?? []).filter((g) => g.items.length > 0),
  actresses: r?.actresses,
  missing: r?.missing,
});

/** 只重搜没搜成的那几类时 types 传什么 (主演跟着 AV 那一类) */
export function typesToRetry(missing: MissingPart[]): string {
  return [...new Set(missing.map((p) => (p.kind === "actresses" ? "av" : p.mediaType)).filter(Boolean))].join(",");
}

/** 把重搜的那几类并进来: 已有的组就地换, 新的组排在最前 (提示原来所在的位置); 还没搜成的留在 missing 里。 */
export function mergeFound(found: Found, retried: Found): Found {
  const again = new Map(retried.groups.map((g) => [g.mediaType, g]));
  const kept = found.groups.map((g) => again.get(g.mediaType) ?? g);
  const added = retried.groups.filter((g) => !found.groups.some((x) => x.mediaType === g.mediaType));
  return { ...found, groups: [...added, ...kept], actresses: retried.actresses ?? found.actresses, missing: retried.missing };
}
