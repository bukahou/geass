/**
 * 胶囊: 筛选项 (题材 / 类型 / 主演 …)。选中 = 反色。给 href 渲染成链接 (筛选写在网址里时)。
 * ⭐ count 是后端给的作品数, 原样显示, ⛔ 前端不算。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { cn } from "./cn";
import s from "./Chip.module.css";

interface ScopeChipProps {
  selected?: boolean;
  onClick?: () => void;
  href?: string;
  count?: number;
  children: ReactNode;
}

export function ScopeChip({ selected = false, onClick, href, count, children }: ScopeChipProps) {
  const body = (
    <>
      {children}
      {count !== undefined && <span className={s.count}>{count}</span>}
    </>
  );
  const cls = cn(s.chip, selected && s.on);
  if (href !== undefined) {
    return (
      <Link href={href} scroll={false} className={cls} aria-current={selected ? "true" : undefined}>
        {body}
      </Link>
    );
  }
  return (
    <button type="button" onClick={onClick} className={cls} aria-pressed={selected}>
      {body}
    </button>
  );
}

/** 一排胶囊 (自动换行) */
export function ChipRow({ children, label }: { children: ReactNode; label?: string }) {
  return (
    <div className={s.chips} role="group" aria-label={label}>
      {children}
    </div>
  );
}
