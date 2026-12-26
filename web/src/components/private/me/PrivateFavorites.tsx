"use client";

/** 私密的收藏 (/private/me/favorites): 类型筛选 + 按类型分段的墙 (见 TypeSections) */
import { useTranslations } from "next-intl";
import { listFavorites } from "@/api/v2/generated/me/me";
import { TypeSections } from "./TypeSections";

export function PrivateFavorites() {
  const t = useTranslations("me");
  return <TypeSections rule="canFavorite" emptyText={t("favoritesEmpty")} load={(p) => listFavorites(p)} hero={{ sub: t("privateMineSub") }} />;
}
