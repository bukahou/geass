"use client";

/**
 * 私密的两种卡 (竖版海报卡 jacket / 横版卡 wide) 与它们的占位 —— 交给通用的 ShapedCard 按样子画。
 * ⭐ 在外壳 (组装点) 经 CardShapesProvider 注入: 通用层 (browse/ShapedCard) 不 import 私密的卡, 依赖方向是 私密 → 通用。
 */
import type { ShapeRenderers } from "@/components/browse/ShapedCard";
import { JacketCard } from "./JacketCard";
import { WideCard } from "./WideCard";
import cs from "./Cards.module.css";

/** 海报卡的占位: 379:538 + 两行字 (不分类型, 所以不读 mediaType) */
function JacketSkeleton() {
  return (
    <div aria-hidden>
      <i className={cs.sk} style={{ aspectRatio: "379 / 538" }} />
      <i className={cs.skLine} style={{ width: "70%" }} />
      <i className={cs.skLine} style={{ width: "44%" }} />
    </div>
  );
}

/** 横版卡的占位: 只有 16:9 的画框 (字压在图上) */
function WideSkeleton() {
  return <i className={cs.sk} style={{ aspectRatio: "16 / 9" }} aria-hidden />;
}

export const privateCardShapes: ShapeRenderers = {
  jacket: { Card: JacketCard, Skeleton: JacketSkeleton },
  wide: { Card: WideCard, Skeleton: WideSkeleton },
};
