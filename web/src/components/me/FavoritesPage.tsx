"use client";

/** 收藏 —— 公开 (/me/favorites) 与私密 (/private/me/favorites) 同一个组件, 只差 domain */
import { useTranslations } from "next-intl";
import { listFavorites } from "@/api/v2/generated/me/me";
import type { ContentDomain } from "@/api/v2/generated/model";
import { CardListPage } from "./CardListPage";
import { FAVORITE_TYPES } from "./meTypes";

export function FavoritesPage({ domain = "public" }: { domain?: ContentDomain }) {
  const t = useTranslations("me");
  return <CardListPage types={FAVORITE_TYPES} domain={domain} emptyText={t("favoritesEmpty")} load={(p) => listFavorites(p)} />;
}
