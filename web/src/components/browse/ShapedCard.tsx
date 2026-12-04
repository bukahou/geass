/**
 * 按卡的样子 (CardShape) 画一张卡 —— 片架与网格共用, 这样「哪一类用哪种卡」只在领域配置里定一次。
 * 外层的链接由调用方包 (与 MediaCardTile / LandscapeCard 同一个约定)。
 * ⭐ 私密的两种卡 (jacket / wide) 自己从卡片字段排字 (private/cards/cardText), 不吃 subtitle / stat。
 */
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { CardSkeleton, LandscapeCard, MediaCardTile } from "@/components/desk";
import { JacketCard } from "@/components/private/cards/JacketCard";
import { WideCard } from "@/components/private/cards/WideCard";
import cs from "@/components/private/cards/Cards.module.css";
import type { SubtitlePart } from "@/components/video/cardSubtitle";
import type { CardShape } from "./domain";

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
  if (shape === "jacket") return <JacketCard card={card} badge={badge} highlight={highlight} progress={progress} />;
  if (shape === "wide") return <WideCard card={card} badge={badge} highlight={highlight} progress={progress} />;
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

/** 一张卡的占位 (与真卡同形): 竖版按这一类的封面比例; 海报卡 379:538 + 两行字; 横的只有画框 */
export function ShapedSkeleton({ shape, mediaType }: { shape: CardShape; mediaType: MediaType }) {
  if (shape === "poster") return <CardSkeleton mediaType={mediaType} />;
  if (shape === "jacket")
    return (
      <div aria-hidden>
        <i className={cs.sk} style={{ aspectRatio: "379 / 538" }} />
        <i className={cs.skLine} style={{ width: "70%" }} />
        <i className={cs.skLine} style={{ width: "44%" }} />
      </div>
    );
  return <i className={cs.sk} style={{ aspectRatio: "16 / 9" }} aria-hidden />;
}

/** 片架的列宽按哪一档 (见 desk/Shelf 的 cols) */
export function railColsOf(shape: CardShape): "jacket" | "screen" | undefined {
  return shape === "jacket" ? "jacket" : shape === "wide" ? "screen" : undefined;
}
