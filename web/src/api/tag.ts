/**
 * ========================================
 * Tag API (geass-go BFF)
 * ========================================
 * 只提供各资源的**在用标签** (仅被至少一部作品关联过的, 无死标签),
 * 各自走网关的 /api/<资源>/used-tags 端点。
 *
 * 全量标签字典 (getTagList / getTagsByType / getAnimeTags / ...) 已于 2026-08-24 删除:
 * 它们走 /api-old/tags, 且没有任何页面调用 —— 筛选器要的从来是"在用标签"而非全量字典,
 * 后者会把从未被使用的预留标签也列进下拉。
 *
 * 兼容映射: 新 BFF Tag 是 {id, name, tagType} (DB 真实结构, 单一 name, 无多语言/颜色),
 * 这里映射回旧 @/types/media Tag {id, nameCn, ...} —— 使页面 + TagFilter 组件零改动。
 */
import { queryAnimeUsedTags } from "@/api/generated/anime/anime";
import { queryDramaUsedTags } from "@/api/generated/drama/drama";
import { queryAvUsedTags } from "@/api/generated/av/av";
import { queryUraAnimeUsedTags } from "@/api/generated/uraanime/uraanime";
import { listThreedUsedTags } from "@/api/generated/threed/threed";
import { listMovieUsedTags } from "@/api/generated/movie/movie";
import { listClipUsedTags } from "@/api/generated/clip/clip";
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
