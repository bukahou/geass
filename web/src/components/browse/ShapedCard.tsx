/**
 * 按卡的样子 (CardShape) 画一张卡 —— 片架与网格共用, 这样「哪一类用哪种卡」只在领域配置里定一次。
 * 外层的链接由调用方包 (与 MediaCardTile / LandscapeCard 同一个约定)。
 */
import type { MediaCard } from "@/api/v2/generated/model";
import { LandscapeCard, MediaCardTile } from "@/components/desk";
import type { SubtitlePart } from "@/components/video/cardSubtitle";
import type { CardShape } from "./domain";
import { WideCoverCard } from "./WideCoverCard";

export interface ShapedCardProps {
  shape: CardShape;
  card: MediaCard;
  subtitle?: string | SubtitlePart[];
  stat?: string;
  badge?: string;
  highlight?: string;
  progress?: number;
  /** 只对横版卡: 大一号的字 (一行三张) */
  large?: boolean;
}

export function ShapedCard({ shape, card, subtitle, stat, badge, highlight, progress, large }: ShapedCardProps) {
  if (shape === "landscape")
    return <LandscapeCard card={card} subtitle={subtitle} stat={stat} badge={badge} highlight={highlight} progress={progress} large={large} />;
  if (shape === "cover") return <WideCoverCard card={card} subtitle={subtitle} stat={stat} badge={badge} highlight={highlight} progress={progress} />;
  return (
    <MediaCardTile
      card={card}
      subtitle={subtitle}
      stat={stat}
      badge={badge}
      highlight={highlight}
      progress={progress}
      noPlay={card.mediaType === "album"}
    />
  );
}
