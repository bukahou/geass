/**
 * ========================================
 * Clip (网络成人短剧) API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/clip), 底层调 orval 生成函数 (src/api/generated/clip)。
 *
 * 端点 (全 POST + JSON body, 每端点一职责):
 *   listClip / rankClip / listClipByTags / listClipByActor / searchClip /
 *   listClipUsedTags / listClipUsedActors / getClipDetail / incrementClipView。
 *
 * 资源特性 (threed 骨架 + actors 维度):
 *   - 多集型 (detail.episodes 含后端拼好的分集 URL 列表, 永远多集嵌套)
 *   - 元数据全可选 (maker 空=网友自制 isAmateur 后端派生)
 *   - actors 检索: 从 used-actors 选确切名字 → by-actor (FIND_IN_SET 精确)
 * 成人内容: 需 role>=2 (网关门禁)。
 */
export {
  listClip,
  rankClip,
  listClipByTags,
  listClipByActor,
  searchClip,
  getClipDetail,
  incrementClipView,
} from "@/api/generated/clip/clip";

export type { Clip, ClipDetail, ClipEpisode, ClipPage } from "@/api/generated/model";

import { listClipUsedActors } from "@/api/generated/clip/clip";

/**
 * clip 在用演员名列表 (去重单名)。走网关 /api/clip/used-actors (POST)。
 * 后端已 split 逗号 + 去重 + 排序, 前端直接渲染下拉, 不自己解析。
 */
export async function getClipUsedActors(): Promise<string[]> {
  const actors = await listClipUsedActors();
  return actors ?? [];
}
