"use client";

/**
 * 在追 —— 上面「更新了」(出了新集的, 横版卡, 左上「新 +N」), 下面在追的网格。
 *
 * ⭐ 「什么算更新」是后端 (library) 的业务规则, 前端只画。数据来自 /me/updates, 顺序照后端给的。
 * ⭐ 「新 +N」只在这一排出现 —— 网格与别处的卡片上不放 (卡片上只有「在追」「已收藏」两种记号)。
 * ⭐ 公开 (/me/follows) 与私密 (/private/me/follows) 同一个组件, 只差 domain。
 * ⚠️ watchedUnknown: 这次取不到看到第几集 —— 只说更新到第几集, 记号换成「已看集数未知」, ⛔ 不显示一个不可信的「新 N」。
 * ⚠️ 这一排取不到只在这一排说、只重试这一排, ⛔ 不拦着下面的网格。一次最多 50 部 (契约上限), 到上限时头部不报部数。
 */
import Link from "next/link";
import { useLocale, useTranslations } from "next-intl";
import { listFollows, listUpdates } from "@/api/v2/generated/me/me";
import type { ContentDomain, UpdateItem } from "@/api/v2/generated/model";
import { BlockSkeleton, LandscapeCard, SectionFailure, Shelf, ShelfRow, useSection, type SectionState } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { cardStat } from "@/components/video/cardSubtitle";
import { CardListPage } from "./CardListPage";
import { FOLLOW_TYPES } from "./meTypes";
import { TZ } from "./format";
import s from "./Me.module.css";

const UPDATES_MAX = 50;

export function FollowsPage({ domain = "public" }: { domain?: ContentDomain }) {
  const t = useTranslations("me");
  const updates = useSection(async () => (await listUpdates({ domain, limit: UPDATES_MAX }))?.items ?? []);
  const list = updates.state.status === "loaded" ? updates.state.data : [];
  const hasRow = updates.state.status !== "loaded" || list.length > 0;
  return (
    <CardListPage
      types={FOLLOW_TYPES}
      domain={domain}
      emptyText={t("followsEmpty")}
      gridTitle={t("followingAll")}
      load={(p) => listFollows(p)}
      heroSub={updates.state.status === "loaded" && list.length > 0 && list.length < UPDATES_MAX ? t("updatesN", { n: list.length }) : undefined}
      heroFeature={list[0]?.card}
      top={hasRow ? <Updates state={updates.state} onRetry={updates.reload} /> : undefined}
    />
  );
}

function Updates({ state, onRetry }: { state: SectionState<UpdateItem[]>; onRetry: () => void }) {
  const t = useTranslations("me");
  const tb = useTranslations("browse");
  const locale = useLocale();
  const day = new Intl.DateTimeFormat(locale, { timeZone: TZ, month: "numeric", day: "numeric" });
  const items = state.status === "loaded" ? state.data : [];
  return (
    <ShelfRow first title={t("updates")} sub={items.length ? t("updatesSub", { n: items.length }) : undefined} noArrows={state.status !== "loaded"}>
      {state.status === "loading" && (
        <Shelf landscape items={[0, 1, 2, 3, 4]} itemKey={(i) => i} renderItem={() => <BlockSkeleton height="auto" className={s.skWide} />} />
      )}
      {state.status === "failed" && (
        <div className={s.rowFail}>
          <SectionFailure onRetry={onRetry} />
        </div>
      )}
      {state.status === "loaded" && (
        <Shelf
          landscape
          items={items}
          itemKey={(u) => `${u.card.mediaType}-${u.card.mediaId}`}
          renderItem={(u) => {
            const known = !u.watchedUnknown && u.watchedEpisode > 0;
            const what = known ? t("updatedTo", { latest: u.latestEpisode, watched: u.watchedEpisode }) : t("updatedToOnly", { latest: u.latestEpisode });
            return (
              <Link href={workHref(u.card.mediaType, u.card.mediaId, { play: true })}>
                <LandscapeCard
                  card={u.card}
                  subtitle={[u.latestAt ? day.format(new Date(u.latestAt)) : null, what].filter(Boolean).join(" · ")}
                  stat={cardStat(u.card, tb)}
                  highlight={u.watchedUnknown ? undefined : t("newEpisodes", { n: u.newEpisodes })}
                  badge={u.watchedUnknown ? t("watchedUnknown") : undefined}
                />
              </Link>
            );
          }}
        />
      )}
    </ShelfRow>
  );
}
