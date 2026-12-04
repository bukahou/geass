"use client";

/**
 * 私密的在追 (/private/me/follows): 更新了 (一排, 左上「新 +N」) + 在追的墙 (按类型分段)。
 *
 * ⭐ 「什么算更新」是后端 (library) 的业务规则, 数据来自 /me/updates?domain=private, 顺序照后端给的。
 * ⭐ 「新 +N」只在这一排出现; watchedUnknown (这次取不到看到第几集) 时只写更新到第几集, 记号换成「已看集数未知」。
 * ⚠️ 这一排取不到只在这一排说、只重试这一排, ⛔ 不拦着下面的墙。一次最多 50 部 (契约上限), 到上限时头部不报部数。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { listFollows, listUpdates } from "@/api/v2/generated/me/me";
import type { UpdateItem } from "@/api/v2/generated/model";
import { SectionFailure, Shelf, ShelfRow, useSection, type SectionState } from "@/components/desk";
import { ShapedCard, ShapedSkeleton, railColsOf } from "@/components/browse/ShapedCard";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { FOLLOW_TYPES } from "@/components/me/meTypes";
import { workHref } from "@/components/shell/routes";
import { CardModeContext } from "../cards/cardMode";
import { TypeSections } from "./TypeSections";

const UPDATES_MAX = 50;

export function PrivateFollows() {
  const t = useTranslations("me");
  const updates = useSection(async () => (await listUpdates({ domain: "private", limit: UPDATES_MAX }))?.items ?? []);
  const list = updates.state.status === "loaded" ? updates.state.data : [];
  const hasRow = updates.state.status !== "loaded" || list.length > 0;
  return (
    <CardModeContext.Provider value={{ volume: true }}>
      <TypeSections
        types={FOLLOW_TYPES}
        emptyText={t("followsEmpty")}
        load={(p) => listFollows(p)}
        hero={{ sub: list.length > 0 && list.length < UPDATES_MAX ? t("updatesN", { n: list.length }) : undefined, feature: list[0]?.card }}
        top={hasRow ? <Updates state={updates.state} onRetry={updates.reload} /> : undefined}
      />
    </CardModeContext.Provider>
  );
}

function Updates({ state, onRetry }: { state: SectionState<UpdateItem[]>; onRetry: () => void }) {
  const t = useTranslations("me");
  const items = state.status === "loaded" ? state.data : [];
  const shape = (u: UpdateItem) => sourceOf(privateDomain, u.card.mediaType)?.card ?? "poster";
  return (
    <ShelfRow first title={t("updates")} sub={items.length ? t("updatesSub", { n: items.length }) : undefined} noArrows={state.status !== "loaded"}>
      {state.status === "loading" && <Shelf items={[0, 1, 2, 3]} cols="screen" itemKey={(i) => i} renderItem={() => <ShapedSkeleton shape="wide" mediaType="threed" />} />}
      {state.status === "failed" && <SectionFailure onRetry={onRetry} />}
      {state.status === "loaded" && (
        <Shelf
          items={items}
          cols={items[0] ? railColsOf(shape(items[0])) : undefined}
          itemKey={(u) => `${u.card.mediaType}-${u.card.mediaId}`}
          renderItem={(u) => (
            <Link href={workHref(u.card.mediaType, u.card.mediaId, { play: true })}>
              <ShapedCard shape={shape(u)} card={u.card} highlight={u.watchedUnknown ? undefined : t("newEpisodes", { n: u.newEpisodes })} badge={u.watchedUnknown ? t("watchedUnknown") : undefined} />
            </Link>
          )}
        />
      )}
    </ShelfRow>
  );
}
