/** 搜索结果与「补上没搜成的那几类」—— 搜索页与搜索面板共用 */
import type { ActressCount, MissingPart, SearchGroup, SearchResult } from "@/api/v2/generated/model";

export interface Found {
  q: string;
  groups: SearchGroup[];
  actresses?: ActressCount[];
  missing?: MissingPart[];
  /** 命中合计 (后端给); 有没搜成的类时没有 */
  total?: number;
}

export const foundOf = (q: string, r: SearchResult | null | undefined): Found => ({
  q,
  groups: (r?.groups ?? []).filter((g) => g.items.length > 0),
  actresses: r?.actresses,
  missing: r?.missing,
  total: r?.total,
});

/**
 * 把重搜一遍的结果并进来: 已有的组就地换, 新的组排在最前 (提示原来所在的位置); 还没搜成的留在 missing 里。
 * ⭐ 重搜的是同一个请求 (各类都搜), 合计才由后端给; 这次反而没搜成、而上次已经列出来的那几类留着, 也不提示。
 */
export function mergeFound(found: Found, retried: Found): Found {
  const again = new Map(retried.groups.map((g) => [g.mediaType, g]));
  const kept = found.groups.map((g) => again.get(g.mediaType) ?? g);
  const added = retried.groups.filter((g) => !found.groups.some((x) => x.mediaType === g.mediaType));
  const shown = (p: MissingPart) => p.kind === "mediaType" && found.groups.some((g) => g.mediaType === p.mediaType);
  const missing = retried.missing?.filter((p) => !shown(p));
  return { ...found, groups: [...added, ...kept], actresses: retried.actresses ?? found.actresses, missing: missing?.length ? missing : undefined, total: retried.total };
}
