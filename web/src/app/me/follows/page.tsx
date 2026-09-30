"use client";

import { listFollows } from "@/api/v2/generated/me/me";
import { CardListPage } from "@/components/me/CardListPage";
import { FOLLOW_TYPES } from "@/components/me/meTypes";

export default function Page() {
  return <CardListPage titleKey="follows" types={FOLLOW_TYPES} load={(p) => listFollows(p)} />;
}
