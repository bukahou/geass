"use client";

/**
 * 类型的显示名 (动漫 / アニメ …)。
 *
 * ⭐ 翻译表的键就是 v2 的 MediaType 枚举值 —— 拿到类型字段直接查, 不需要中间映射。
 * ⚠️ 这是方案决策 ④ 的落地: 展示文案在前端按 key 翻译, 后端不改。
 */
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";

export function useMediaTypeLabel(): (mediaType: MediaType) => string {
  const t = useTranslations("desk.mediaType");
  return (mediaType) => t(mediaType);
}
