"use client";

/**
 * 【恰好两行】的海报网格 —— 视频首页每一段用它。列数随容器宽度变, 行数固定为 2。
 *
 * ⭐ 为什么是两行: 一进来就要看到每一类的"满满一块", 但三类要能在一两屏里都露面;
 *   一行太单薄 (像货架), 三行以上第二类就被推出首屏了。
 *
 * ⚠️ 为什么用测量而不是纯 CSS: 纯 CSS 的做法是 grid-auto-rows:0 + overflow:hidden 藏掉多余的行,
 *   但被藏掉的行之间的 row-gap【仍然占高度】, 段落底部会多出一截来历不明的空白。
 *   ⇒ 量出容器宽度 → 算出一行能放几列 → 只渲染 列数×2 张。
 * ⚠️ 与 PosterGrid 用同一套最小列宽 (窄屏 132 / 宽屏 164), 两个页面的卡片大小一致。
 */
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { MediaCardTile, coverAspect } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { cardStat, cardSubtitleParts } from "./cardSubtitle";

const GAP = 16;
/** 与 PosterGrid 的 minmax 一致 */
export function minColumnWidth(containerWidth: number, wide = false): number {
  // ⭐ 横版封面 (AV / 里番 / 3D / 短剧) 列更宽 —— 同宽的话横图只有竖图一半高, 看不清画面
  // 列宽按设计稿 (.grid --min): 宽屏竖版 150 / 横版 236; 手机都是 100 —— 390 宽的屏上一行三张
  if (wide) return containerWidth >= 868 ? 236 : 100;
  return containerWidth >= 868 ? 150 : 100;
}
export function columnsFor(width: number, wide = false): number {
  const min = minColumnWidth(width, wide);
  return Math.max(2, Math.floor((width + GAP) / (min + GAP)));
}

export function TwoRowGrid({
  items,
  skeletonType = "anime",
  onColumns,
}: {
  items: MediaCard[] | null;
  skeletonType?: MediaType;
  /** 列数变化时通知调用方 (「换一换」按一屏 = 列数 × 2 翻页) */
  onColumns?: (cols: number) => void;
}) {
  const t = useTranslations("browse");
  const box = useRef<HTMLDivElement>(null);
  const [cols, setCols] = useState(6);
  const wide = coverAspect(skeletonType) > 1;

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(([entry]) => setCols(columnsFor(entry.contentRect.width, wide)));
    ro.observe(el);
    return () => ro.disconnect();
  }, [wide]);
  // ⚠️ 必须是花括号体: 写成 () => onColumns?.(cols) 会把它的返回值 (一个数字) 当成 effect 的清理函数,
  //   React 清理时调用一个数字 → "i is not a function", 整页崩 (2026-10-10 dev 实测)。tsc 拦不住。
  useEffect(() => {
    onColumns?.(cols);
  }, [cols, onColumns]);

  const style = { gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))`, columnGap: GAP, rowGap: 24 };
  return (
    <div ref={box}>
      {items === null ? (
        <div className="grid" style={style} aria-busy="true">
          {Array.from({ length: cols * 2 }, (_, i) => (
            <div key={i}>
              <div className="skeleton rounded-cover" style={{ aspectRatio: coverAspect(skeletonType) }} />
              <div className="skeleton mt-2 h-3.5 w-3/4 rounded" />
            </div>
          ))}
        </div>
      ) : (
        <ul className="grid" style={style}>
          {items.slice(0, cols * 2).map((card) => (
            <li key={`${card.mediaType}-${card.mediaId}`}>
              <Link href={workHref(card.mediaType, card.mediaId)} className="group block">
                <MediaCardTile card={card} subtitle={cardSubtitleParts(card, t)} stat={cardStat(card, t)} />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
