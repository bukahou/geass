"use client";

/**
 * 在追 —— 上面「更新了」(出了新集的), 下面全部在追的网格; 有新集的卡片左上角「新 N 集」。
 *
 * ⭐ 「什么算更新」是后端 (library) 的业务规则, 前端只画。数据来自 /me/updates。
 * ⭐ 公开 (/me/follows) 与私密 (/private/me/follows) 同一个组件, 只差 domain。
 * ⚠️ watchedUnknown: 这次取不到看到第几集 —— 只说更新到第几集, ⛔ 不显示一个不可信的「新 N 集」。
 * ⚠️ 角标取不到 (updates 失败) 只是不显示, ⛔ 不拦着列表本身。updates 一次最多 50 部 (契约上限)。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { listFollows, listUpdates } from "@/api/v2/generated/me/me";
import type { ContentDomain, UpdateItem } from "@/api/v2/generated/model";
import { Badge, DeskCover, coverAspect, useSection } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { CardListPage, MeSection } from "./CardListPage";
import { FOLLOW_TYPES } from "./meTypes";
import s from "./Me.module.css";

export function FollowsPage({ domain = "public" }: { domain?: ContentDomain }) {
  const t = useTranslations("me");
  const { state } = useSection(async () => (await listUpdates({ domain, limit: 50 }).catch(() => null))?.items ?? []);
  const updates = state.status === "loaded" ? state.data : [];
  const byKey = new Map(updates.map((u) => [`${u.card.mediaType}-${u.card.mediaId}`, u]));
  return (
    <CardListPage
      types={FOLLOW_TYPES}
      domain={domain}
      emptyText={t("followsEmpty")}
      gridTitle={t("followingAll")}
      load={(p) => listFollows(p)}
      top={updates.length > 0 ? <Updates items={updates} /> : undefined}
      highlightFor={(c) => {
        const u = byKey.get(`${c.mediaType}-${c.mediaId}`);
        if (!u) return undefined;
        return u.watchedUnknown ? t("updatedToEp", { latest: u.latestEpisode }) : t("newEpisodes", { n: u.newEpisodes });
      }}
    />
  );
}

function Updates({ items }: { items: UpdateItem[] }) {
  const t = useTranslations("me");
  return (
    <MeSection title={t("updates")} count={items.length}>
      <ul className={s.upd}>
        {items.map((u) => (
          <li key={`${u.card.mediaType}-${u.card.mediaId}`}>
            <Link href={workHref(u.card.mediaType, u.card.mediaId, { play: true })}>
              <DeskCover url={u.card.coverUrl} aspect={coverAspect(u.card.mediaType)} alt="" />
              <span style={{ minWidth: 0 }}>
                <h3>{u.card.title}</h3>
                <p>{u.watchedUnknown ? t("updatedToOnly", { latest: u.latestEpisode }) : t("updatedTo", { latest: u.latestEpisode, watched: u.watchedEpisode })}</p>
              </span>
              <span className={s.right}>{u.watchedUnknown ? <Badge tone="line">{t("watchedUnknown")}</Badge> : <Badge tone="ac">{t("newEpisodes", { n: u.newEpisodes })}</Badge>}</span>
            </Link>
          </li>
        ))}
      </ul>
    </MeSection>
  );
}
