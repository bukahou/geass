/**
 * ========================================
 * Tag API (geass-go BFF)
 * ========================================
 * 底层调生成的 listTags (GET /api/tags?type=)。
 *
 * 兼容映射: 新 BFF Tag 是 {id, name, tagType} (DB 真实结构, 单一 name, 无多语言/颜色),
 * 这里映射回旧 @/types/media Tag {id, nameCn, nameJp?, nameEn?, tagType, color?} ——
 * 使 anime/av/ura-anime 页面 + TagFilter 组件零改动 (它们读 nameCn=name, color=undefined 无样式)。
 * 待这些资源页面各自迁移时, 可改为直接用生成 Tag 类型, 去掉本映射。
 *
 * tag_type 即资源分组: anime / drama / av / lifan(里番=ura-anime)。
 */
import { queryAnimeUsedTags } from "@/api/generated/anime/anime";
import { queryDramaUsedTags } from "@/api/generated/drama/drama";
import { queryAvUsedTags } from "@/api/generated/av/av";
import { queryUraAnimeUsedTags } from "@/api/generated/uraanime/uraanime";
import { listThreedUsedTags } from "@/api/generated/threed/threed";
import { listMovieUsedTags } from "@/api/generated/movie/movie";
import { listClipUsedTags } from "@/api/generated/clip/clip";
import { queryTags } from "@/api/generated/tag/tag";
import type { Tag as BffTag } from "@/api/generated/model";
import type { Tag, TagListResponse } from "@/types/media";

// 新 BFF Tag → 旧 Tag 形状 (兼容现有页面/组件)
function toLegacyTag(t: BffTag): Tag {
  return {
    id: t.id,
    nameCn: t.name,
    nameJp: undefined,
    nameEn: undefined,
    tagType: t.tagType,
    color: undefined,
  };
}

async function fetchTags(type?: string): Promise<TagListResponse> {
  const tags = await queryTags(type ? { type } : undefined);
  return (tags ?? []).map(toLegacyTag);
}

/** 全部标签 */
export async function getTagList(): Promise<TagListResponse> {
  return fetchTags();
}

/** 按资源类型取标签 (anime/drama/av/lifan) */
export async function getTagsByType(params: { tagType: string }): Promise<TagListResponse> {
  return fetchTags(params.tagType);
}

/** anime 用到的标签 (全量字典, 含未被任何 anime 使用的预留标签) */
export async function getAnimeTags(): Promise<TagListResponse> {
  return fetchTags("anime");
}

/**
 * anime 在用标签 (仅被至少一部 anime 关联过的, 无死标签)。
 * 走网关 /api/anime/used-tags (编排 anime.ListUsedTagIDs + tag.ListByIDs),
 * 复用 toLegacyTag → 跟 getAnimeTags 同结构, 页面渲染零改。
 */
export async function getAnimeUsedTags(): Promise<TagListResponse> {
  const tags = await queryAnimeUsedTags();
  return (tags ?? []).map(toLegacyTag);
}

/**
 * drama 在用题材标签 (仅被至少一部 drama 关联过的, 无死标签)。
 * 走网关 /api/drama/used-tags, 复用 toLegacyTag → 跟全量标签同结构。
 */
export async function getDramaUsedTags(): Promise<TagListResponse> {
  const tags = await queryDramaUsedTags();
  return (tags ?? []).map(toLegacyTag);
}

/** av 在用题材标签 (仅被至少一部 av 关联过的, 无死标签)。走网关 /api/av/used-tags。 */
export async function getAvUsedTags(): Promise<TagListResponse> {
  const tags = await queryAvUsedTags();
  return (tags ?? []).map(toLegacyTag);
}

/** AV 用到的标签 (全量字典, 含未使用的预留标签) */
export async function getAvTags(): Promise<TagListResponse> {
  return fetchTags("av");
}

/** 里番 (ura-anime) 用到的标签 — DB tag_type = "lifan" (全量字典) */
export async function getUraAnimeTags(): Promise<TagListResponse> {
  return fetchTags("lifan");
}

/** 里番在用题材标签 (无死标签)。走网关 /api/uraanime/used-tags。 */
export async function getUraAnimeUsedTags(): Promise<TagListResponse> {
  const tags = await queryUraAnimeUsedTags();
  return (tags ?? []).map(toLegacyTag);
}

/** 3D 在用题材标签 (无死标签)。走网关 /api/threed/used-tags (POST)。 */
export async function getThreedUsedTags(): Promise<TagListResponse> {
  const tags = await listThreedUsedTags();
  return (tags ?? []).map(toLegacyTag);
}

/** clip 在用题材标签 (无死标签)。走网关 /api/clip/used-tags (POST)。 */
export async function getClipUsedTags(): Promise<TagListResponse> {
  const tags = await listClipUsedTags();
  return (tags ?? []).map(toLegacyTag);
}

/** 电影在用类型标签 (无死标签)。走网关 /api/movie/used-tags (POST)。 */
export async function getMovieUsedTags(): Promise<TagListResponse> {
  const tags = await listMovieUsedTags();
  return (tags ?? []).map(toLegacyTag);
}
