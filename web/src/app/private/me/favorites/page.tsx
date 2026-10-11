"use client";

import { listFavorites } from "@/api/v2/generated/me/me";
import { CardListPage } from "@/components/me/CardListPage";
import { FAVORITE_TYPES } from "@/components/me/meTypes";

export default function Page() {
  return <CardListPage titleKey="favorites" types={FAVORITE_TYPES} domain="private" load={(p) => listFavorites(p)} />;
}
