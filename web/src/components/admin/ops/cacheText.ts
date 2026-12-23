/** 缓存的几样叫法: 运维页的表与操作记录共用 */
import type { AdminCacheKey, AdminCacheState, MediaType } from "@/api/v2/generated/model";
import { adminTypeName } from "../format";

/** 没有 key = 全部 */
export function cacheName(key: AdminCacheKey | undefined, typeLabel: (t: MediaType) => string): string {
  if (key === undefined) return "全部";
  return key === "tag" ? "标签库" : adminTypeName(key, typeLabel);
}

export const CACHE_STATE_NAME: Record<AdminCacheState, string> = { ok: "正常", unreachable: "连不上", disabled: "没有启用" };
