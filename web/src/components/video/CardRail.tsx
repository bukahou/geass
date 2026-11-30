"use client";

/**
 * 一条作品货架 (卡片 + 登录后的小记号), 以及"自己取数"的版本 (加载 / 空 / 失败三态各管各的)。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { MediaCardTile, SectionEmpty, SectionFailure, SectionSkeleton, Shelf, useSection } from "@/components/desk";
import { useCardMarks } from "@/components/me/useCardMarks";
import { workHref } from "@/components/shell/routes";
import { cardStat, cardSubtitleParts } from "./cardSubtitle";

export function CardRail({ cards, mediaType, ranked, label }: { cards: MediaCard[]; mediaType?: MediaType; ranked?: boolean; label?: string }) {
  const t = useTranslations("browse");
  const mark = useCardMarks(cards);
  const items = cards.map((card, i) => ({ card, i }));
  return (
    <Shelf
      items={items}
      mediaType={mediaType ?? cards[0]?.mediaType}
      itemKey={({ card }) => `${card.mediaType}-${card.mediaId}`}
      label={label}
      renderItem={({ card, i }) => (
        <Link href={workHref(card.mediaType, card.mediaId)}>
          <MediaCardTile
            card={card}
            subtitle={cardSubtitleParts(card, t)}
            stat={cardStat(card, t)}
            badge={mark(card)}
            rank={ranked ? i + 1 : undefined}
            noPlay={card.mediaType === "album"}
          />
        </Link>
      )}
    />
  );
}

/** 自己取数的货架: 骨架按这一类的封面比例画, 失败只重试这一条, 空了写明为什么 */
export function LoadedRail({
  load,
  mediaType,
  ranked,
  emptyText,
  refreshKey,
}: {
  load: () => Promise<MediaCard[]>;
  mediaType: MediaType;
  ranked?: boolean;
  emptyText?: string;
  refreshKey?: number;
}) {
  const t = useTranslations("browse");
  const { state, reload } = useSection(load, refreshKey);
  if (state.status === "loading") return <SectionSkeleton mediaType={mediaType} />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  if (state.data.length === 0) return <SectionEmpty>{emptyText ?? t("grid.empty")}</SectionEmpty>;
  return <CardRail cards={state.data} mediaType={mediaType} ranked={ranked} />;
}
