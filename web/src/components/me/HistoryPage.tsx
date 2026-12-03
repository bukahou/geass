"use client";

/**
 * 观看历史 (/me/history) —— 顶上「没看完的」(公开时), 下面「全部记录」按天分组的行, 可按类型筛。
 *
 * ⭐ 头部: 「N 部没看完 · 最近一次是今天 21:14」, 底图取「没看完的」第一部 (没有就取最近一条记录)。
 * ⭐ 公开与私密分开 (2026-10-11): /me/history 只有公开 (后端缺省); 私密区的 /private/me/history 带 domain=private。
 *   同一个组件, 只差 domain —— 过滤在后端数据库里做, 分页准确。
 */
import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { listContinueWatching } from "@/api/v2/generated/me/me";
import type { ContentDomain, PlayState } from "@/api/v2/generated/model";
import { ShelfRow, useSection } from "@/components/desk";
import { MeTypeChips, useMeTypes } from "./MeTypeChips";
import { HISTORY_TYPES } from "./meTypes";
import { HistoryList } from "./HistoryList";
import { Unfinished, type ContinueData, type ContinueItem } from "./Unfinished";
import { useMeHero } from "./meHero";
import { whenLabel } from "./format";

export function HistoryPage({ domain = "public" }: { domain?: ContentDomain }) {
  return (
    <Suspense>
      <HistoryContent domain={domain} />
    </Suspense>
  );
}

function HistoryContent({ domain }: { domain: ContentDomain }) {
  const t = useTranslations("me");
  const locale = useLocale();
  const allowed = useMeTypes(HISTORY_TYPES, domain);
  const raw = useSearchParams().get("type");
  const type = allowed.find((mt) => mt === raw) ?? null;
  const withContinue = domain === "public";
  const cont = useSection<ContinueData>(async () => {
    if (!withContinue) return { items: [], more: false };
    const page = await listContinueWatching({ limit: 20 });
    return { items: (page?.items ?? []).filter((x): x is ContinueItem => !!x.card), more: !!page?.nextCursor };
  });
  const [latest, setLatest] = useState<PlayState | null>(null);

  const contItems = cont.state.status === "loaded" ? cont.state.data.items : [];
  const contExact = cont.state.status === "loaded" && !cont.state.data.more;
  const sub = [
    contExact && contItems.length > 0 ? t("unfinishedN", { n: contItems.length }) : null,
    latest?.playedAt ? t("lastPlayed", { when: whenLabel(latest.playedAt, locale, t) }) : null,
  ].filter(Boolean);
  useMeHero({ sub: sub.join(" · ") || undefined, feature: contItems[0]?.card ?? latest?.card ?? null });

  const continueShown = withContinue && !(cont.state.status === "loaded" && contItems.length === 0);
  return (
    <>
      {withContinue && <Unfinished state={cont.state} onRetry={cont.reload} />}
      <ShelfRow first={!continueShown} title={t("allHistory")} sub={t("byDay")} noArrows>
        <MeTypeChips types={allowed} current={type} />
        {/* key 随筛选变: 条件一变整张列表重建, 游标一并清空 */}
        <HistoryList key={type ?? "all"} type={type} domain={domain} onFirst={type === null ? setLatest : undefined} />
      </ShelfRow>
    </>
  );
}
