"use client";

/**
 * 一条作品片架 (卡片 + 登录后的小记号), 以及"自己取数"的版本 (加载 / 空 / 失败三态各管各的)。
 *
 * ⭐ 卡的样子 (shape) 由调用方按领域配置给: 竖版卡 / 16:9 横版卡 / 私密的海报卡与横版卡; 列宽跟着卡的样子分档。
 * ⭐ 记号只有「在追」「已收藏」(useCardMarks); 进度线只在「接着看」那一排 (见 ContinueRow)。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { SectionFailure, SectionSkeleton, Shelf, useSection } from "@/components/desk";
import { useCardMarks } from "@/components/me/useCardMarks";
import { workHref } from "@/components/shell/routes";
import type { CardShape } from "@/components/browse/domain";
import { ShapedCard, ShapedSkeleton, railColsOf } from "@/components/browse/ShapedCard";
import { LandscapeSkeleton } from "./LandscapeSkeleton";
import { cardStat, cardSubtitleParts } from "./cardSubtitle";

export function CardRail({
  cards,
  mediaType,
  label,
  shape = "poster",
}: {
  cards: MediaCard[];
  mediaType?: MediaType;
  label?: string;
  shape?: CardShape;
}) {
  const t = useTranslations("browse");
  const mark = useCardMarks(cards);
  return (
    <Shelf
      items={cards}
      mediaType={mediaType ?? cards[0]?.mediaType}
      landscape={shape === "landscape"}
      cols={railColsOf(shape)}
      itemKey={(card) => `${card.mediaType}-${card.mediaId}`}
      label={label}
      renderItem={(card) => (
        <Link href={workHref(card.mediaType, card.mediaId)}>
          <ShapedCard
            shape={shape}
            card={card}
            subtitle={cardSubtitleParts(card, t)}
            stat={cardStat(card, t)}
            badge={mark(card)}
          />
        </Link>
      )}
    />
  );
}

/** 一排的占位: 与真实卡片同形 (竖版按这一类的封面比例, 横的按横版卡) */
export function RailSkeleton({ mediaType, shape = "poster" }: { mediaType: MediaType; shape?: CardShape }) {
  if (shape === "poster") return <SectionSkeleton mediaType={mediaType} />;
  if (shape === "landscape") return <LandscapeSkeleton />;
  return (
    <div aria-busy="true">
      <Shelf items={[0, 1, 2, 3, 4, 5, 6, 7]} cols={railColsOf(shape)} itemKey={(i) => i} renderItem={() => <ShapedSkeleton shape={shape} mediaType={mediaType} />} />
    </div>
  );
}

/** 自己取数的片架 (段头另有别的东西时用; 整段自己取数用 LoadedShelf): 占位与真卡同形, 失败只重试这一排; 空了不出现 */
export function LoadedRail({ load, mediaType, shape = "poster" }: { load: () => Promise<MediaCard[]>; mediaType: MediaType; shape?: CardShape }) {
  const { state, reload } = useSection(load);
  if (state.status === "loading") return <RailSkeleton mediaType={mediaType} shape={shape} />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  if (state.data.length === 0) return null;
  return <CardRail cards={state.data} mediaType={mediaType} shape={shape} />;
}
