"use client";

/**
 * 一条横向货架。真理源: iOS `ShelfRow` + `ShelfMetrics`。
 *
 * ⭐ 卡宽按类型的封面朝向给 (shelfCardWidth), 让不同比例的卡高落在同一个带里。
 * ⚠️ 首页"最新入库"与片库的标签货架【共用这一个组件】—— 两条货架上下挨着,
 *   卡高差一点就看得出来, ⛔ 不要各写各的。
 *
 * # Web 比 iOS 多的一件事: 左右翻页按钮
 * 触屏手指一划就走, 但桌面鼠标没有横向滚轮 (只有 Shift+滚轮, 几乎没人知道)。
 * ⇒ ≥600px 且鼠标悬停时出现 ‹ › 按钮, 一次翻一屏。
 * ⚠️ 按钮在滚到头时隐藏 —— 一个点了没反应的按钮比没有更糟。
 */
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import type { MediaType } from "@/api/v2/generated/model";
import { shelfCardWidth } from "./mediaType";
import { cn } from "./cn";

interface ShelfProps<T> {
  items: T[];
  /** 这条货架是哪一类 —— 决定卡宽。⛔ 混合类型的货架请按项传 mediaTypeOf */
  mediaType?: MediaType;
  /** 混合类型货架 (如"正在看") 每一项自己的类型 */
  mediaTypeOf?: (item: T) => MediaType;
  itemKey: (item: T) => string | number;
  renderItem: (item: T) => ReactNode;
  posterWidth?: number;
  className?: string;
  /** 给无障碍读屏用的货架名 */
  label?: string;
}

export function Shelf<T>({
  items,
  mediaType,
  mediaTypeOf,
  itemKey,
  renderItem,
  posterWidth = 116,
  className,
  label,
}: ShelfProps<T>) {
  const scroller = useRef<HTMLUListElement>(null);
  const [edges, setEdges] = useState({ atStart: true, atEnd: true });

  const measure = useCallback(() => {
    const el = scroller.current;
    if (!el) return;
    setEdges({
      atStart: el.scrollLeft <= 1,
      // ⚠️ 留 1px 容差: 高分屏上 scrollLeft 是小数, 严格相等会让"末尾"永远判不到
      atEnd: el.scrollLeft + el.clientWidth >= el.scrollWidth - 1,
    });
  }, []);

  useEffect(() => {
    measure();
    const el = scroller.current;
    if (!el) return;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [measure, items.length]);

  const page = (dir: 1 | -1) => {
    const el = scroller.current;
    if (!el) return;
    // 翻 90% 一屏: 留一点上一屏的尾巴, 让眼睛知道自己翻到了哪
    el.scrollBy({ left: dir * el.clientWidth * 0.9, behavior: "smooth" });
  };

  return (
    <div className={cn("group/shelf relative", className)}>
      <ul
        ref={scroller}
        onScroll={measure}
        aria-label={label}
        className="desk-shelf-scroll flex snap-x gap-2.5 overflow-x-auto"
      >
        {items.map((item) => {
          const type = mediaTypeOf ? mediaTypeOf(item) : mediaType;
          const width = type ? shelfCardWidth(type, posterWidth) : posterWidth;
          return (
            <li key={itemKey(item)} className="shrink-0 snap-start" style={{ width }}>
              {renderItem(item)}
            </li>
          );
        })}
      </ul>
      {!edges.atStart && <PageButton side="left" onClick={() => page(-1)} />}
      {!edges.atEnd && <PageButton side="right" onClick={() => page(1)} />}
    </div>
  );
}

function PageButton({ side, onClick }: { side: "left" | "right"; onClick: () => void }) {
  const Icon = side === "left" ? ChevronLeft : ChevronRight;
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={side === "left" ? "上一屏" : "下一屏"}
      className={cn(
        // ⚠️ 窄屏 (<600, 触屏为主) 不出按钮; 宽屏悬停或键盘聚焦时才出现
        "absolute top-[calc(50%-1.5rem)] hidden size-8 -translate-y-1/2 items-center justify-center",
        "rounded-full border-[0.5px] border-desk-line bg-desk-raised text-desk-ink shadow-sm",
        "opacity-0 transition-opacity focus-visible:opacity-100 group-hover/shelf:opacity-100 min-[600px]:flex",
        side === "left" ? "left-1" : "right-1",
      )}
    >
      <Icon className="size-4" />
    </button>
  );
}
