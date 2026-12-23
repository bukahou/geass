"use client";

/**
 * 历史页顶上的「没看完的」—— 一排横版卡, 底边进度线, 「第 9 集 · 还剩 11 分钟」, 点了接着放。
 *
 * ⭐ 「哪些算没看完」是后端 (history 的续看列表 /me/continue) 的规则, 前端只画。
 * ⭐ 这里是「我的」(公开) 的历史页; 私密的「没看完的」在私密区里 (private/sections/ContinueRow)。
 * ⭐ 数量只在一页就取完时显示 (有下一页时那是一个不准的数)。
 * ⭐ 没有可接着看的就整排不出现; 加载中先出标题与同形的占位; 失败只在这一排说、只重试这一排。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MissingPart, PlayState } from "@/api/v2/generated/model";
import { BlockSkeleton, LandscapeCard, MissingNote, SectionFailure, Shelf, ShelfRow, countWithMissing, type Refilled, type SectionState } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { cardStat } from "@/components/video/cardSubtitle";
import { useCardMarks } from "./useCardMarks";
import { minutesLabel, remainingSeconds } from "./format";
import s from "./Me.module.css";

export type ContinueItem = PlayState & { card: NonNullable<PlayState["card"]> };
export type ContinueData = { items: ContinueItem[]; more: boolean; missing?: MissingPart[] };

/** 一共几部没看完 (没取到的也算在内); 还有下一页时说不准 */
export const unfinishedTotal = (d: ContinueData) => (d.more ? undefined : countWithMissing(d.items.length, d.missing));

export function Unfinished({ state, onRetry, onRefill }: { state: SectionState<ContinueData>; onRetry: () => void; onRefill: () => Promise<Refilled> }) {
  const t = useTranslations("me");
  const tb = useTranslations("browse");
  const items = state.status === "loaded" ? state.data.items : [];
  const mark = useCardMarks(items.map((x) => x.card));
  if (state.status === "loaded" && items.length === 0) return null;
  const total = state.status === "loaded" ? unfinishedTotal(state.data) : undefined;
  const sub = total !== undefined ? t("nTitles", { n: total }) : undefined;
  return (
    <ShelfRow first title={t("unfinished")} sub={sub} noArrows={state.status !== "loaded"}>
      {state.status === "loading" && (
        <Shelf landscape items={[0, 1, 2, 3, 4]} itemKey={(i) => i} renderItem={() => <BlockSkeleton height="auto" className={s.skWide} />} />
      )}
      {state.status === "failed" && (
        <div className={s.rowFail}>
          <SectionFailure onRetry={onRetry} />
        </div>
      )}
      {state.status === "loaded" && <MissingNote parts={state.data.missing} onRetry={onRefill} />}
      {state.status === "loaded" && (
        <Shelf
          landscape
          items={items}
          itemKey={(x) => `${x.mediaType}-${x.mediaId}`}
          renderItem={(x) => {
            const left = remainingSeconds(x.watchedSeconds, x.totalSeconds);
            const sub = [x.episode && x.card.totalEpisodes !== undefined ? t("episode", { ep: x.episode }) : null, left !== null ? t("leftTime", { time: minutesLabel(left, t) }) : null].filter(Boolean).join(" · ");
            return (
              <Link href={workHref(x.mediaType, x.mediaId, { play: true })}>
                <LandscapeCard card={x.card} subtitle={sub || undefined} stat={cardStat(x.card, tb)} badge={mark(x.card)} progress={x.progressPercent / 100} />
              </Link>
            );
          }}
        />
      )}
    </ShelfRow>
  );
}
