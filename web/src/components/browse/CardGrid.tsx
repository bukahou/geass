"use client";

/**
 * 已经拿到手的一组卡片排成网格 (不翻页) —— 季度段、片单详情等。登录后带「在追 / 已收藏」。
 * 要滚动翻页的列表用 video/PosterGrid。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { ASPECT, CardSkeleton, MediaCardTile, coverAspect } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useCardMarks } from "@/components/me/useCardMarks";
import { workHref } from "@/components/shell/routes";
import { cardStat, cardSubtitleParts } from "@/components/video/cardSubtitle";
import g from "@/components/video/PosterGrid.module.css";

export function CardGrid({ cards, mediaType, skeleton = 0 }: { cards: MediaCard[]; mediaType: MediaType; skeleton?: number }) {
  const t = useTranslations("browse");
  const mark = useCardMarks(cards);
  const a = coverAspect(mediaType);
  return (
    <ul className={cn(g.grid, a === ASPECT.square && g.square, a > ASPECT.square && g.wide)}>
      {cards.map((c) => (
        <li key={`${c.mediaType}-${c.mediaId}`} className={g.item}>
          <Link href={workHref(c.mediaType, c.mediaId)}>
            <MediaCardTile card={c} subtitle={cardSubtitleParts(c, t)} stat={cardStat(c, t)} badge={mark(c)} />
          </Link>
        </li>
      ))}
      {Array.from({ length: skeleton }, (_, i) => (
        <li key={`sk-${i}`}>
          <CardSkeleton mediaType={mediaType} />
        </li>
      ))}
    </ul>
  );
}
