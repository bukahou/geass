"use client";

/**
 * 在追 —— 出了新集的作品带「新 N 集」角标 (B7-07, 数据来自 /me/updates)。
 * ⭐ 公开 (/me/follows) 与私密 (/private/me/follows) 同一个组件, 只差 domain (2026-10-11 检索与「我的」分开)。
 * ⚠️ 角标取不到 (updates 失败) 只是不显示, ⛔ 不拦着列表本身。
 * ⚠️ updates 一次最多 50 部 (契约上限); 在追超过 50 部且都出了新集时, 排在后面的不带角标。
 */
import { useTranslations } from "next-intl";
import { listFollows, listUpdates } from "@/api/v2/generated/me/me";
import type { ContentDomain } from "@/api/v2/generated/model";
import { useSection } from "@/components/desk";
import { CardListPage } from "./CardListPage";
import { FOLLOW_TYPES } from "./meTypes";

export function FollowsPage({ domain = "public" }: { domain?: ContentDomain }) {
  const t = useTranslations("me");
  const { state } = useSection(async () => {
    const r = await listUpdates({ domain, limit: 50 }).catch(() => null);
    // ⚠️ watchedUnknown: 这次取不到看到第几集, newEpisodes 不可信 —— 只说更新到第几集
    return new Map((r?.items ?? []).map((u) => [`${u.card.mediaType}-${u.card.mediaId}`, u]));
  });
  const updates = state.status === "loaded" ? state.data : undefined;
  return (
    <CardListPage
      titleKey="follows"
      types={FOLLOW_TYPES}
      domain={domain}
      load={(p) => listFollows(p)}
      badgeFor={(c) => {
        const u = updates?.get(`${c.mediaType}-${c.mediaId}`);
        if (!u) return undefined;
        return u.watchedUnknown ? t("updatedToEp", { latest: u.latestEpisode }) : t("newEpisodes", { n: u.newEpisodes });
      }}
    />
  );
}
