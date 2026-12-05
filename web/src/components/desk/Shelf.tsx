"use client";

/**
 * 一条横向货架, 以及带段头的一整段 (ShelfRow)。
 *
 * ⭐ 列宽按封面朝向分档 (竖版 / 方形一档, 横版封面一档, 16:9 的横版卡一档), 让不同比例的卡高落在同一个带里;
 *   右边露出半张, 告诉人"还有"。一屏露几张跟着屏宽走 (见 Shelf.module.css)。
 * ⭐ 桌面鼠标没有横向滚轮: 段头有左右翻页钮, 一次翻 86% 一屏 (留一点上一屏的尾巴, 眼睛知道翻到了哪);
 *   滚到头时那一侧的按钮变灰 —— 一个点了没反应的按钮比没有更糟。窄屏 (触屏为主) 不出按钮。
 */
import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { ChevronLeft, ChevronRight } from "lucide-react";
import type { MediaType } from "@/api/v2/generated/model";
import { smoothOrInstant } from "./reducedMotion";
import { ASPECT, coverAspect } from "./mediaType";
import { cn } from "./cn";
import s from "./Shelf.module.css";

interface ShelfProps<T> {
  items: T[];
  /** 这条货架是哪一类 —— 决定列宽 (横版封面宽一档) */
  mediaType?: MediaType;
  /** 放的是 16:9 的横版卡 (LandscapeCard) */
  landscape?: boolean;
  /** 私密区的几档列宽: 竖版海报卡 / 横版卡 / 人像图块 (一屏多露几张) */
  cols?: "jacket" | "screen" | "people";
  itemKey: (item: T) => string | number;
  renderItem: (item: T) => ReactNode;
  className?: string;
  /** 给读屏用的货架名 */
  label?: string;
}

export function Shelf<T>({ items, mediaType, landscape, cols, itemKey, renderItem, className, label }: ShelfProps<T>) {
  const wide = !landscape && !cols && mediaType ? coverAspect(mediaType) > ASPECT.square : false;
  return (
    <div className={cn(s.wrap, className)}>
      <ul className={cn(s.rail, wide && s.wide, landscape && s.landscape, cols && s[cols])} data-rail aria-label={label}>
        {items.map((item) => (
          <li key={itemKey(item)}>{renderItem(item)}</li>
        ))}
      </ul>
    </div>
  );
}

interface ShelfRowProps {
  title: ReactNode;
  /** 段头标题后的一句说明 (窄屏不显示) */
  sub?: ReactNode;
  /** 「全部」入口 */
  more?: { label: string; href: string };
  /** 标题前的一个色点 (番剧季度) */
  dot?: string;
  /** 段头右侧再放的东西 (按钮等) */
  actions?: ReactNode;
  /** 不出翻页钮 (内容不是横向货架时) */
  noArrows?: boolean;
  /** 紧接在页头下面的第一段: 上边距小一点 */
  first?: boolean;
  className?: string;
  children: ReactNode;
}

export function ShelfRow({ title, sub, more, dot, actions, noArrows, first, className, children }: ShelfRowProps) {
  const t = useTranslations("state");
  const box = useRef<HTMLElement>(null);
  const [edges, setEdges] = useState({ start: true, end: true });
  const rail = () => box.current?.querySelector<HTMLElement>("[data-rail]") ?? null;

  const measure = useCallback(() => {
    const el = box.current?.querySelector<HTMLElement>("[data-rail]");
    if (!el) return;
    // ⚠️ 留 1px 容差: 高分屏上 scrollLeft 是小数, 严格相等会让"末尾"永远判不到
    setEdges({ start: el.scrollLeft <= 1, end: el.scrollLeft + el.clientWidth >= el.scrollWidth - 1 });
  }, []);

  useEffect(() => {
    if (noArrows) return;
    const el = box.current;
    if (!el) return;
    // 货架里的内容是异步来的: 盯住整段的变化, 内容到了再量
    const mo = new MutationObserver(() => {
      const r = el.querySelector<HTMLElement>("[data-rail]");
      if (r && !r.dataset.watched) {
        r.dataset.watched = "1";
        r.addEventListener("scroll", measure, { passive: true });
      }
      measure();
    });
    mo.observe(el, { childList: true, subtree: true });
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    const r = el.querySelector<HTMLElement>("[data-rail]");
    if (r) {
      r.dataset.watched = "1";
      r.addEventListener("scroll", measure, { passive: true });
    }
    measure();
    return () => {
      mo.disconnect();
      ro.disconnect();
      el.querySelector<HTMLElement>("[data-rail]")?.removeEventListener("scroll", measure);
    };
  }, [measure, noArrows]);

  const page = (dir: 1 | -1) => {
    const el = rail();
    if (el) el.scrollBy({ left: dir * el.clientWidth * 0.86, behavior: smoothOrInstant() });
  };

  return (
    <section ref={box} className={cn(s.row, first && s.first, className)}>
      <div className={s.head}>
        {dot && <i className={s.dot} style={{ background: dot }} aria-hidden />}
        <h2>{title}</h2>
        {sub && <span className={s.sub}>{sub}</span>}
        {more ? (
          <Link href={more.href} className={s.more}>
            {more.label}
            <ChevronRight />
          </Link>
        ) : (
          <span className={s.spacer} />
        )}
        {actions}
        {!noArrows && (
          <span className={s.arrows}>
            <button type="button" onClick={() => page(-1)} disabled={edges.start} aria-label={t("prev")}>
              <ChevronLeft />
            </button>
            <button type="button" onClick={() => page(1)} disabled={edges.end} aria-label={t("next")}>
              <ChevronRight />
            </button>
          </span>
        )}
      </div>
      {children}
    </section>
  );
}
