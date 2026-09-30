"use client";

/**
 * 顶带右: 今天一张 —— 「看」与「听」【各一张卡】。真理源: iOS `TodayHero` / 今日推荐。
 *
 * ⛔ 两件事不能装回同一张卡里用一条线隔开 —— iOS 用户否掉过那种做法
 *   (「界限很模糊, 一眼看不清是视频还是音乐」)。三层界限: 模块之间用卡, 卡内用身份标。
 *
 * ⭐ 数据来自 /me/today: 【确定性挑选】(种子 = 用户 + JST 当天), 同一天刷新多少次都是同一部。
 *   所以右上角写"明天换" —— 告诉用户这不是随机, 不必反复刷新。
 */
import Link from "next/link";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { getTodayPick } from "@/api/v2/generated/me/me";
import type { MediaCard, TodayPick } from "@/api/v2/generated/model";
import { DeskCard, DeskCover, SectionEmpty, SectionFailure, coverAspect, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useSection, type SectionState } from "./useSection";
import { workHref } from "./workHref";
import { cardSubtitle } from "./cardSubtitle";

/**
 * 两张卡共用一次请求 —— 由页面取一次再分给两张卡。
 * ⚠️ 204 (库里一部作品、一张专辑都没有) 时 axios 给的是空串, 这里归一成 null。
 */
export function useTodayPick(refreshKey: number) {
  return useSection<TodayPick | null>(async () => (await getTodayPick()) || null, refreshKey);
}

type TodayState = ReturnType<typeof useTodayPick>;

export function TodayWatchPane({ today }: { today: TodayState }) {
  const t = useTranslations("home.today");
  return (
    <DeskCard title={<IdentityChip kind="watch" />} trailing={t("tomorrow")}>
      <TodayBody state={today.state} onRetry={today.reload} pick={(p) => p.video}>
        {(card) => <WatchHero card={card} />}
      </TodayBody>
    </DeskCard>
  );
}

export function TodayListenPane({ today }: { today: TodayState }) {
  return (
    <DeskCard title={<IdentityChip kind="listen" />}>
      <TodayBody state={today.state} onRetry={today.reload} pick={(p) => p.album}>
        {(card) => <ListenRow card={card} />}
      </TodayBody>
    </DeskCard>
  );
}

function TodayBody({
  state,
  onRetry,
  pick,
  children,
}: {
  state: SectionState<TodayPick | null>;
  onRetry: () => void;
  pick: (p: TodayPick) => MediaCard | undefined;
  children: (card: MediaCard) => React.ReactNode;
}) {
  const t = useTranslations("home.today");
  if (state.status === "loading") return <div className="skeleton h-24 rounded-panel" aria-busy="true" />;
  if (state.status === "failed") return <SectionFailure onRetry={onRetry} />;
  const card = state.data ? pick(state.data) : undefined;
  return card ? <>{children(card)}</> : <SectionEmpty>{t("empty")}</SectionEmpty>;
}

/**
 * 身份标: 看 = 实心墨色, 听 = 琥珀描边。真理源: iOS `DeskIdentityChip`。
 * ⭐ 一眼分清这张卡是视频还是音乐, 靠的是它而不是标题文字。
 */
function IdentityChip({ kind }: { kind: "watch" | "listen" }) {
  const t = useTranslations("home.today");
  return (
    <span
      className={cn(
        "inline-block rounded-full px-2.5 py-0.5 font-sans text-caption font-semibold",
        kind === "watch" ? "bg-cta-fill text-cta-ink" : "border-[0.5px] border-accent text-accent-text",
      )}
    >
      {t(kind)}
    </span>
  );
}

/**
 * 视频那一件: 海报在左, 文字在右。
 * ⭐ 封面按【高度】定尺寸 (150), 再收一道宽度上限 (140) —— 这一格推的可能是任何影视类型,
 *   朝向不一, 不收上限的话 16:9 会占满整张卡把文字挤没。超限时让高度让步, ⛔ 不是把图压扁。
 * ⭐ 正文整体垂直居中 —— iOS 用户指出过"标题和按钮之间空白太多"(顶对齐 + 把按钮压到底的后果)。
 */
function WatchHero({ card }: { card: MediaCard }) {
  const t = useTranslations("home.today");
  const home = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const ratio = coverAspect(card.mediaType);
  const height = Math.min(150, 140 / ratio);
  const meta = [typeLabel(card.mediaType), cardSubtitle(card, home)].filter(Boolean).join(" · ");

  return (
    <div className="flex items-center gap-3">
      <div className="shrink-0" style={{ width: height * ratio }}>
        <DeskCover url={card.coverUrl} aspect={ratio} alt={card.title} />
      </div>
      <div className="flex min-w-0 flex-col gap-1">
        <span className="line-clamp-2 font-serif text-row-title font-extrabold text-ink">{card.title}</span>
        {meta && <span className="truncate text-card-sub text-faint">{meta}</span>}
        <div className="mt-2 flex gap-2">
          <Link
            href={workHref(card.mediaType, card.mediaId, { play: true })}
            className="inline-flex items-center gap-1 rounded-full bg-cta-fill px-3 py-1 text-caption text-cta-ink"
          >
            <Play className="size-3 fill-current" />
            {t("play")}
          </Link>
          <Link
            href={workHref(card.mediaType, card.mediaId)}
            className="rounded-full border-[0.5px] border-line px-3 py-1 text-caption text-ink hover:bg-sunken"
          >
            {t("detail")}
          </Link>
        </div>
      </div>
    </div>
  );
}

/** 听那一件: 一条方形专辑横行 */
function ListenRow({ card }: { card: MediaCard }) {
  return (
    <Link href={workHref(card.mediaType, card.mediaId)} className="flex items-center gap-3 rounded-panel hover:bg-sunken">
      <div className="w-14 shrink-0">
        <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} />
      </div>
      <div className="flex min-w-0 flex-col">
        <span className="truncate text-row-title font-semibold text-ink">{card.title}</span>
        {card.artist && <span className="truncate text-card-sub text-faint">{card.artist}</span>}
      </div>
    </Link>
  );
}
