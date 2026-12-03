"use client";

/**
 * 一组搜索结果怎么排 —— 搜索面板与搜索页共用。
 *
 *   横版的类 (电影 / 剧集: 横版卡; AV / 3D …: 横版封面卡)  一行四张
 *   其余 (动画、专辑 …)                                    小封面, 面板里一行八张
 *   歌曲                                                    歌曲行 (点了就放)
 *
 * ⭐ 哪一类用哪种卡只在领域配置里定一次 (browse/domains.ts 的 card), 这里只查表, ⛔ 不另列类型清单。
 * ⭐ 登录后卡片上带「在追 / 已收藏」(useCardMarks)。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { CardSkeleton, MediaCardTile, coverAspect } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import type { CardShape } from "@/components/browse/domain";
import { privateDomain, videoDomain } from "@/components/browse/domains";
import { ShapedCard } from "@/components/browse/ShapedCard";
import { useCardMarks } from "@/components/me/useCardMarks";
import { SongRows } from "@/components/music/SongRows";
import { workHref } from "@/components/shell/routes";
import { cardStat, cardSubtitleParts } from "@/components/video/cardSubtitle";
import s from "./Search.module.css";

const SOURCES = [...videoDomain.types, ...privateDomain.types];

/** 这一类的卡是什么样子 (领域配置里没有的类型 = 竖版小封面) */
export function cardShapeOf(mediaType: MediaType): CardShape {
  return SOURCES.find((x) => x.mediaType === mediaType)?.card ?? "poster";
}

/** 横版的类一行放几张、竖版的放几张 (面板) —— 也是面板里每组最多显示几张 */
export const PER_ROW = { wide: 4, poster: 8 } as const;

export function ResultCards({ cards, mediaType, dense, onPick }: { cards: MediaCard[]; mediaType: MediaType; dense?: boolean; onPick?: () => void }) {
  const t = useTranslations("browse");
  const mark = useCardMarks(cards);
  if (mediaType === "song") return <SongRows songs={cards} />;
  const shape = cardShapeOf(mediaType);
  const wide = shape !== "poster";
  return (
    <ul className={cn(s.grid, wide ? s.wide : s.poster, dense && s.dense)}>
      {cards.map((c) => (
        <li key={`${c.mediaType}-${c.mediaId}`}>
          <Link href={workHref(c.mediaType, c.mediaId)} onClick={onPick}>
            {wide ? (
              <ShapedCard shape={shape} card={c} subtitle={cardSubtitleParts(c, t)} stat={cardStat(c, t)} badge={mark(c)} />
            ) : (
              <MediaCardTile card={c} subtitle={cardSubtitleParts(c, t)} stat={cardStat(c, t)} badge={mark(c)} noPlay={c.mediaType === "album"} />
            )}
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** 与真实结果同形的占位 */
export function ResultSkeleton({ mediaType, count = 8 }: { mediaType: MediaType; count?: number }) {
  const shape = cardShapeOf(mediaType);
  const ratio = shape === "cover" ? coverAspect(mediaType) : 16 / 9;
  return (
    <ul className={cn(s.grid, shape === "poster" ? s.poster : s.wide)} aria-busy="true">
      {Array.from({ length: count }, (_, i) => (
        <li key={i}>{shape === "poster" ? <CardSkeleton mediaType={mediaType} /> : <i className={s.sk} style={{ aspectRatio: ratio }} />}</li>
      ))}
    </ul>
  );
}
