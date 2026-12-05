/**
 * 分段切换 —— 同一组内容换一种看法 (按季度 / 按评分 …)、或「我的」各页签。
 * 当前项高亮; 给 href 的项是链接 (状态写在网址里: 可分享、后退回到上一个)。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { cn } from "./cn";
import s from "./Seg.module.css";

export interface SegItem {
  key: string;
  label: ReactNode;
  href?: string;
  onClick?: () => void;
  count?: number;
}

export function Seg({ items, value, label, className }: { items: SegItem[]; value: string | null; label?: string; className?: string }) {
  return (
    <nav className={cn(s.seg, className)} aria-label={label}>
      {items.map((it) => {
        const on = it.key === value;
        const cls = cn(s.item, on && s.on);
        const body = (
          <>
            {it.label}
            {it.count !== undefined && <span className={s.count}>{it.count}</span>}
          </>
        );
        return it.href !== undefined ? (
          <Link key={it.key} href={it.href} scroll={false} className={cls} aria-current={on ? "page" : undefined}>
            {body}
          </Link>
        ) : (
          <button key={it.key} type="button" onClick={it.onClick} className={cls} aria-pressed={on}>
            {body}
          </button>
        );
      })}
    </nav>
  );
}
