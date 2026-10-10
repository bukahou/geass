"use client";

/**
 * 在追 —— 出了新集的作品带「新 N 集」角标 (B7-07, 数据来自 /me/updates)。
 * ⚠️ 角标取不到 (updates 失败) 只是不显示, ⛔ 不拦着列表本身。
 * ⚠️ updates 一次最多 50 部 (契约上限); 在追超过 50 部且都出了新集时, 排在后面的不带角标。
 */
import { useTranslations } from "next-intl";
import { listFollows, listUpdates } from "@/api/v2/generated/me/me";
import { useSection } from "@/components/desk";
import { CardListPage } from "@/components/me/CardListPage";
import { FOLLOW_TYPES } from "@/components/me/meTypes";

export default function Page() {
  const t = useTranslations("me");
  const { state } = useSection(async () => {
    const r = await listUpdates({ limit: 50 }).catch(() => null);
    return new Map((r?.items ?? []).map((u) => [`${u.card.mediaType}-${u.card.mediaId}`, u.newEpisodes]));
  });
  const updates = state.status === "loaded" ? state.data : undefined;
  return (
    <CardListPage
      titleKey="follows"
      types={FOLLOW_TYPES}
      load={(p) => listFollows(p)}
      badgeFor={(c) => {
        const n = updates?.get(`${c.mediaType}-${c.mediaId}`);
        return n ? t("newEpisodes", { n }) : undefined;
      }}
    />
  );
}
