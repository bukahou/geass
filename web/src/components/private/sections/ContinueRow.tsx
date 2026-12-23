"use client";

/**
 * 私密的「接着看」(首页) /「没看完的」(观看历史) —— 横版卡用横版剧照, 底边进度线, 「番号 · 还剩 12 分钟」, 点了接着放。
 *
 * ⭐ 「哪些算没看完」是后端 (/me/continue?domain=private) 的规则, 前端只画。
 * ⭐ 没有可接着看的就整排不出现; 加载中出同形的占位; 失败只在这一排说、只重试这一排。
 * ⭐ 数量只在一页就取完时显示 (有下一页时那是一个不准的数)。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { listContinueWatching } from "@/api/v2/generated/me/me";
import { MissingNote, SectionFailure, Shelf, ShelfRow, useSection, type Refilled, type SectionState } from "@/components/desk";
import { ShapedSkeleton } from "@/components/browse/ShapedCard";
import { workHref } from "@/components/shell/routes";
import { minutesLabel, remainingSeconds } from "@/components/me/format";
import { unfinishedTotal, type ContinueData, type ContinueItem } from "@/components/me/Unfinished";
import { WideCard } from "../cards/WideCard";

export async function loadPrivateContinue(): Promise<ContinueData> {
  const page = await listContinueWatching({ domain: "private", limit: 20 });
  return { items: (page?.items ?? []).filter((x): x is ContinueItem => !!x.card), more: !!page?.nextCursor, missing: page?.missing };
}

/** 自己取数的版本 (首页) */
export function ContinueRow({ title, more }: { title: string; more?: { label: string; href: string } }) {
  const { state, reload, refill } = useSection(loadPrivateContinue);
  return <ContinueShelf title={title} more={more} state={state} onRetry={reload} onRefill={refill} />;
}

export function ContinueShelf({ title, more, state, onRetry, onRefill, first }: { title: string; more?: { label: string; href: string }; state: SectionState<ContinueData>; onRetry: () => void; onRefill: () => Promise<Refilled>; first?: boolean }) {
  const t = useTranslations("me");
  const items = state.status === "loaded" ? state.data.items : [];
  if (state.status === "loaded" && items.length === 0) return null;
  const total = state.status === "loaded" ? unfinishedTotal(state.data) : undefined;
  const sub = total !== undefined ? t("unfinishedN", { n: total }) : undefined;
  return (
    <ShelfRow first={first} title={title} sub={sub} more={more} noArrows={state.status !== "loaded"}>
      {state.status === "failed" && <SectionFailure onRetry={onRetry} />}
      {state.status === "loading" && <Shelf items={[0, 1, 2, 3]} cols="screen" itemKey={(i) => i} renderItem={() => <ShapedSkeleton shape="wide" mediaType="av" />} />}
      {state.status === "loaded" && <MissingNote parts={state.data.missing} onRetry={onRefill} />}
      {state.status === "loaded" && (
        <Shelf
          items={items}
          cols="screen"
          itemKey={(x) => `${x.mediaType}-${x.mediaId}`}
          renderItem={(x) => {
            const left = remainingSeconds(x.watchedSeconds, x.totalSeconds);
            const sub = [x.card.code, x.episode && x.card.totalEpisodes ? t("episode", { ep: x.episode }) : null, left !== null ? t("leftTime", { time: minutesLabel(left, t) }) : null].filter(Boolean).join(" · ");
            return (
              <Link href={workHref(x.mediaType, x.mediaId, { play: true })}>
                <WideCard card={x.card} still sub={sub} progress={x.progressPercent / 100} />
              </Link>
            );
          }}
        />
      )}
    </ShelfRow>
  );
}
