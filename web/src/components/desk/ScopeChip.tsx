/**
 * 胶囊: 筛选项 (题材 / 类型 / 主演 …)。选中 = 反色。给 href 渲染成链接 (筛选写在网址里时)。
 * ⭐ count 是后端给的作品数, 原样显示, ⛔ 前端不算; 跨库的音声计数传后端的段拼好的字 (「9 集 · 127 首」)。
 * ⭐ 页内筛选 (换题材 / 只看 / 类型) 传 keepScroll: 留在原位看结果; 跳到别的页的胶囊 (作品页标签、首页按题材逛) 不传, 照常回页顶。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { cn } from "./cn";
import s from "./Chip.module.css";

interface ScopeChipProps {
  selected?: boolean;
  onClick?: () => void;
  href?: string;
  count?: number | string;
  /** 页内筛选: 换筛选条件时不回页顶 */
  keepScroll?: boolean;
  children: ReactNode;
}

export function ScopeChip({ selected = false, onClick, href, count, keepScroll = false, children }: ScopeChipProps) {
  const body = (
    <>
      {children}
      {count !== undefined && <span className={s.count}>{count}</span>}
    </>
  );
  const cls = cn(s.chip, selected && s.on);
  if (href !== undefined) {
    return (
      <Link href={href} scroll={!keepScroll} className={cls} aria-current={selected ? "true" : undefined}>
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
