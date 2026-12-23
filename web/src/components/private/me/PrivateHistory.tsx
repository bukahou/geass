"use client";

/**
 * 私密的观看历史 (/private/me/history): 没看完的 (横版卡带进度) + 全部记录 (按天分组的行, 可按类型筛)。
 * ⭐ 「没看完的」= /me/continue?domain=private, 「全部记录」= /me/history?domain=private; 过滤都在后端, 分页准确。
 * ⭐ 头部: 「N 部没看完 · 最近一次是今天 21:14」, 底图取没看完的第一部 (没有就取最近一条记录)。
 */
import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import type { PlayState } from "@/api/v2/generated/model";
import { ShelfRow, useSection } from "@/components/desk";
import { HistoryList } from "@/components/me/HistoryList";
import { unfinishedTotal } from "@/components/me/Unfinished";
import { MeTypeChips, useMeTypes } from "@/components/me/MeTypeChips";
import { HISTORY_TYPES } from "@/components/me/meTypes";
import { useMeHero } from "@/components/me/meHero";
import { whenLabel } from "@/components/me/format";
import { headlineOf } from "../cards/cardText";
import { ContinueShelf, loadPrivateContinue } from "../sections/ContinueRow";

export function PrivateHistory() {
  return (
    <Suspense>
      <HistoryContent />
    </Suspense>
  );
}

function HistoryContent() {
  const t = useTranslations("me");
  const tc = useTranslations("private.card");
  const locale = useLocale();
  const allowed = useMeTypes(HISTORY_TYPES, "private");
  const raw = useSearchParams().get("type");
  const type = allowed.find((mt) => mt === raw) ?? null;
  const cont = useSection(loadPrivateContinue);
  const [latest, setLatest] = useState<PlayState | null>(null);
  const items = cont.state.status === "loaded" ? cont.state.data.items : [];
  const total = cont.state.status === "loaded" ? unfinishedTotal(cont.state.data) : undefined;
  const sub = [total ? t("unfinishedN", { n: total }) : null, latest?.playedAt ? t("lastPlayed", { when: whenLabel(latest.playedAt, locale, t) }) : null].filter(Boolean);
  useMeHero({ sub: sub.join(" · ") || undefined, feature: items[0]?.card ?? latest?.card ?? null });
  const contShown = !(cont.state.status === "loaded" && items.length === 0);
  return (
    <>
      <ContinueShelf first title={t("unfinished")} state={cont.state} onRetry={cont.reload} onRefill={cont.refill} />
      <ShelfRow first={!contShown} title={t("allHistory")} sub={t("byDay")} noArrows>
        <MeTypeChips types={allowed} current={type} />
        {/* key 随筛选变: 条件一变整张列表重建, 游标一并清空 */}
        <HistoryList key={type ?? "all"} type={type} domain="private" onFirst={type === null ? setLatest : undefined} titleOf={(c) => headlineOf(c, tc)} />
      </ShelfRow>
    </>
  );
}
