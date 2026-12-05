"use client";

/**
 * 按卡的样子 (CardShape) 画一张卡 —— 片架与网格共用, 这样「哪一类用哪种卡」只在领域配置里定一次。
 * 外层的链接由调用方包 (与 MediaCardTile / LandscapeCard 同一个约定)。
 *
 * ⭐ 依赖方向: 这里是通用层, 只认识通用的两种卡 (poster / landscape)。领域自己的卡 (私密的 jacket / wide)
 *   由领域实现、在外壳 (组装点) 经 CardShapesProvider 注入, 这里按样子查表画 —— ⛔ 通用层不 import 领域的卡。
 *   查不到 (没注入) 的样子按 poster 画, 不报错。
 */
import { createContext, useContext, type ComponentType } from "react";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { CardSkeleton, LandscapeCard, MediaCardTile } from "@/components/desk";
import type { SubtitlePart } from "@/components/video/cardSubtitle";
import type { CardShape } from "./domain";
import b from "./Browse.module.css";

/** 领域卡吃的字段 (它们自己从卡片字段排字, 不吃 subtitle / stat) */
export interface ShapeCardProps {
  card: MediaCard;
  badge?: string;
  highlight?: string;
  progress?: number;
}

/** 一种样子的卡与它的占位 (与真卡同形) */
export interface ShapeRenderer {
  Card: ComponentType<ShapeCardProps>;
  Skeleton: ComponentType<{ mediaType: MediaType }>;
}

export type ShapeRenderers = Partial<Record<CardShape, ShapeRenderer>>;

const ShapesContext = createContext<ShapeRenderers>({});

/** 注入领域自己的卡 (外壳里包一次) */
export const CardShapesProvider = ShapesContext.Provider;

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
  const injected = useContext(ShapesContext)[shape];
  if (injected) return <injected.Card card={card} badge={badge} highlight={highlight} progress={progress} />;
  if (shape === "landscape")
    return <LandscapeCard card={card} subtitle={subtitle} stat={stat} badge={badge} highlight={highlight} progress={progress} large={large} />;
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

/** 一张卡的占位 (与真卡同形): 竖版按这一类的封面比例; 领域卡用它自己的占位; 横版只有画框 */
export function ShapedSkeleton({ shape, mediaType }: { shape: CardShape; mediaType: MediaType }) {
  const injected = useContext(ShapesContext)[shape];
  if (injected) return <injected.Skeleton mediaType={mediaType} />;
  if (shape === "landscape") return <i className={b.landSk} aria-hidden />;
  return <CardSkeleton mediaType={mediaType} />;
}

/** 片架的列宽按哪一档 (见 desk/Shelf 的 cols) */
export function railColsOf(shape: CardShape): "jacket" | "screen" | undefined {
  return shape === "jacket" ? "jacket" : shape === "wide" ? "screen" : undefined;
}
