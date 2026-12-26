"use client";

/** 收藏 (/me/favorites, 只有公开; 私密的收藏在私密区里: private/me/PrivateFavorites) */
import { useTranslations } from "next-intl";
import { listFavorites } from "@/api/v2/generated/me/me";
import { CardListPage } from "./CardListPage";

export function FavoritesPage() {
  const t = useTranslations("me");
  return <CardListPage rule="canFavorite" emptyText={t("favoritesEmpty")} load={(p) => listFavorites(p)} />;
}
