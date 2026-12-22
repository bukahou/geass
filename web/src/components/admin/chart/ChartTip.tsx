"use client";

/** 图上的提示层: 跟着指针 (或键盘选中的那一根), 不出屏幕。内容在表格或读屏文字里也都有, 不是唯一出处。 */
import { useLayoutEffect, useRef } from "react";
import s from "./Chart.module.css";

export interface TipContent {
  title: string;
  rows: { color?: string; label: string; value?: string }[];
}

export function ChartTip({ x, y, content }: { /** 视口坐标 */ x: number; y: number; content: TipContent }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const { width, height } = el.getBoundingClientRect();
    // 右边放不下就翻到左边, 不压住正在看的那一根
    const right = x + 14;
    const left = right + width <= window.innerWidth - 8 ? right : x - 14 - width;
    el.style.left = `${Math.max(8, left)}px`;
    el.style.top = `${Math.max(8, y - height - 12)}px`;
  });
  return (
    <div ref={ref} className={s.tip} aria-hidden>
      <b>{content.title}</b>
      {content.rows.map((r) => (
        <div key={r.label}>
          {r.color && <i style={{ background: r.color }} />}
          {r.label}
          {r.value !== undefined && <span>{r.value}</span>}
        </div>
      ))}
    </div>
  );
}
